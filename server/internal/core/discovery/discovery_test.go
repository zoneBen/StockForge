package discovery

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

func TestParseProbe(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		nonce  string
		wantOK bool
	}{
		{name: "magic only", input: ProbeMagic, wantOK: true},
		{name: "with nonce", input: ProbeMagic + " abc123", nonce: "abc123", wantOK: true},
		{name: "trailing newline", input: ProbeMagic + "\r\n", wantOK: true},
		{name: "wrong magic", input: "HELLO STOCKFORGE", wantOK: false},
		{name: "empty", input: "", wantOK: false},
		{name: "oversized nonce", input: ProbeMagic + " " + strings.Repeat("x", nonceMaxBytes+1), wantOK: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nonce, ok := ParseProbe([]byte(tc.input))
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if nonce != tc.nonce {
				t.Fatalf("nonce = %q, want %q", nonce, tc.nonce)
			}
		})
	}
}

func TestCandidateURLs(t *testing.T) {
	t.Run("public URL preferred and normalized", func(t *testing.T) {
		urls := CandidateURLs("https://erp.example.com/api/v1/", "0.0.0.0:8080", net.ParseIP("192.168.1.20"))
		if len(urls) == 0 || urls[0] != "https://erp.example.com" {
			t.Fatalf("urls = %v, want public URL first", urls)
		}
	})

	t.Run("loopback public URL is not advertised", func(t *testing.T) {
		urls := CandidateURLs("http://127.0.0.1:8080", "127.0.0.1:8080", nil)
		if len(urls) != 0 {
			t.Fatalf("urls = %v, want none for loopback bind", urls)
		}
	})

	t.Run("explicit LAN bind", func(t *testing.T) {
		urls := CandidateURLs("", "192.168.1.10:9090", nil)
		want := "http://192.168.1.10:9090"
		if len(urls) != 1 || urls[0] != want {
			t.Fatalf("urls = %v, want [%s]", urls, want)
		}
	})

	t.Run("no duplicates", func(t *testing.T) {
		urls := CandidateURLs("http://192.168.1.10:9090", "192.168.1.10:9090", nil)
		if len(urls) != 1 {
			t.Fatalf("urls = %v, want a single deduplicated URL", urls)
		}
	})
}

func TestBuildReply(t *testing.T) {
	cfg := Config{
		Name:      "Main Warehouse",
		PublicURL: "https://erp.example.com",
		Bind:      "0.0.0.0:8080",
		Version:   "1.2.3",
	}
	data, err := BuildReply(cfg, net.ParseIP("192.168.1.50"), "nonce-1")
	if err != nil {
		t.Fatalf("BuildReply: %v", err)
	}
	var reply Reply
	if err := json.Unmarshal(data, &reply); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if reply.Service != Service || reply.Protocol != Protocol || reply.ProtocolVersion != ProtocolVersion {
		t.Fatalf("unexpected envelope: %+v", reply)
	}
	if reply.URL != "https://erp.example.com" || reply.ServerVersion != "1.2.3" {
		t.Fatalf("unexpected payload: %+v", reply)
	}
	if reply.Nonce != "nonce-1" || reply.APIPrefix != APIPrefix {
		t.Fatalf("unexpected nonce/api prefix: %+v", reply)
	}
}

func TestBuildReplyRequiresReachableURL(t *testing.T) {
	_, err := BuildReply(Config{Bind: "127.0.0.1:8080"}, net.ParseIP("192.168.1.2"), "")
	if err == nil {
		t.Fatal("expected an error for a loopback-only listener")
	}
}

func TestResponderServesProbes(t *testing.T) {
	// Reserve a port, then close it so Responder can bind it.
	free, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := free.LocalAddr().(*net.UDPAddr).Port
	_ = free.Close()

	responder, err := New(Config{
		Enabled:   true,
		Port:      port,
		Name:      "Test Server",
		PublicURL: "http://stockforge.test:8080",
		Bind:      "0.0.0.0:8080",
		Version:   "test",
	}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := responder.Start(ctx)
	defer responder.Close()

	client, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()
	if _, err := client.Write([]byte(ProbeMagic + " nonce-42")); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 2048)
	n, err := client.Read(buf)
	if err != nil {
		t.Fatalf("read reply: %v", err)
	}
	var reply Reply
	if err := json.Unmarshal(buf[:n], &reply); err != nil {
		t.Fatalf("unmarshal reply: %v", err)
	}
	if reply.Nonce != "nonce-42" || reply.URL != "http://stockforge.test:8080" {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	select {
	case err := <-errCh:
		t.Fatalf("responder exited early: %v", err)
	default:
	}
}

func TestIsLoopbackURL(t *testing.T) {
	cases := map[string]bool{
		"http://127.0.0.1:8080":   true,
		"http://localhost:8080":   true,
		"http://[::1]:8080":       true,
		"http://192.168.1.2:8080": false,
		"https://erp.example.com": false,
	}
	for input, want := range cases {
		if got := isLoopbackURL(input); got != want {
			t.Errorf("isLoopbackURL(%q) = %v, want %v", input, got, want)
		}
	}
}
