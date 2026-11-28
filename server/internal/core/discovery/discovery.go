// Package discovery answers LAN UDP probes so desktop and mobile clients can
// auto-fill the API base URL. Clients still support manual entry for WAN or
// port-forwarded deployments; discovery is an optional convenience.
//
// Wire format (protocol v1):
//
//	probe:   STOCKFORGE_DISCOVER_V1 [nonce]
//	reply:   {"service":"stockforge","protocol":"stockforge-discovery",...}
//
// The responder only answers exact magic probes, replies unicast to the probe
// source, and never includes credentials or database details.
package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	// Service identifies StockForge replies.
	Service = "stockforge"
	// Protocol identifies the discovery protocol.
	Protocol = "stockforge-discovery"
	// ProtocolVersion is the current reply schema version.
	ProtocolVersion = 1
	// DefaultPort is the UDP port used for discovery probes.
	DefaultPort = 47777
	// ProbeMagic is the fixed probe prefix.
	ProbeMagic = "STOCKFORGE_DISCOVER_V1"
	// APIPrefix is advertised to clients so they can append it safely.
	APIPrefix = "/api/v1"

	probeMaxBytes = 256
	nonceMaxBytes = 64
	readTimeout   = 2 * time.Second
)

// Config controls the UDP responder.
type Config struct {
	Enabled   bool
	Port      int
	Name      string
	PublicURL string
	Bind      string
	Version   string
}

// Reply is the JSON payload sent to a probe.
type Reply struct {
	Service         string   `json:"service"`
	Protocol        string   `json:"protocol"`
	ProtocolVersion int      `json:"protocol_version"`
	Name            string   `json:"name"`
	ServerVersion   string   `json:"server_version"`
	URL             string   `json:"url"`
	URLs            []string `json:"urls"`
	APIPrefix       string   `json:"api_prefix"`
	Nonce           string   `json:"nonce,omitempty"`
}

// Responder serves LAN discovery probes until the context is cancelled.
type Responder struct {
	cfg    Config
	logger *slog.Logger
	conn   *net.UDPConn
}

// New creates a responder. It does not open a socket until Start is called.
func New(cfg Config, logger *slog.Logger) (*Responder, error) {
	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return nil, fmt.Errorf("discovery port must be between 1 and 65535, got %d", cfg.Port)
	}
	if strings.TrimSpace(cfg.Name) == "" {
		host, err := os.Hostname()
		if err == nil {
			cfg.Name = strings.TrimSpace(host)
		}
		if cfg.Name == "" {
			cfg.Name = "StockForge"
		}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Responder{cfg: cfg, logger: logger}, nil
}

// Start binds the UDP socket and serves probes until ctx is cancelled. It
// returns immediately; bind errors are reported through the returned channel.
func (r *Responder) Start(ctx context.Context) <-chan error {
	errCh := make(chan error, 1)
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: r.cfg.Port})
	if err != nil {
		errCh <- fmt.Errorf("listen udp discovery :%d: %w", r.cfg.Port, err)
		close(errCh)
		return errCh
	}
	r.conn = conn
	r.logger.Info("lan discovery listening", "udp_port", r.cfg.Port, "name", r.cfg.Name)

	go func() {
		defer close(errCh)
		go func() {
			<-ctx.Done()
			_ = conn.Close()
		}()
		_ = r.serve(conn)
		if ctx.Err() != nil {
			return
		}
		errCh <- errors.New("lan discovery stopped unexpectedly")
	}()
	return errCh
}

// Close stops the responder if it is running.
func (r *Responder) Close() error {
	if r.conn == nil {
		return nil
	}
	return r.conn.Close()
}

func (r *Responder) serve(conn *net.UDPConn) error {
	buf := make([]byte, probeMaxBytes)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			r.logger.Warn("lan discovery read failed", "error", err)
			continue
		}
		nonce, ok := ParseProbe(buf[:n])
		if !ok {
			continue
		}
		payload, err := BuildReply(r.cfg, addr.IP, nonce)
		if err != nil {
			r.logger.Warn("lan discovery reply failed", "error", err)
			continue
		}
		if _, err := conn.WriteToUDP(payload, addr); err != nil {
			r.logger.Warn("lan discovery write failed", "remote", addr.String(), "error", err)
		}
	}
}

// ParseProbe validates a probe and returns its optional nonce.
func ParseProbe(buf []byte) (string, bool) {
	if len(buf) < len(ProbeMagic) || !bytes.HasPrefix(buf, []byte(ProbeMagic)) {
		return "", false
	}
	rest := bytes.TrimSpace(buf[len(ProbeMagic):])
	if len(rest) > nonceMaxBytes {
		return "", false
	}
	return string(rest), true
}

// BuildReply renders the reply for a probe from senderIP.
func BuildReply(cfg Config, senderIP net.IP, nonce string) ([]byte, error) {
	urls := CandidateURLs(cfg.PublicURL, cfg.Bind, senderIP)
	if len(urls) == 0 {
		return nil, errors.New("no reachable server URL to advertise")
	}
	reply := Reply{
		Service:         Service,
		Protocol:        Protocol,
		ProtocolVersion: ProtocolVersion,
		Name:            cfg.Name,
		ServerVersion:   cfg.Version,
		URL:             urls[0],
		URLs:            urls,
		APIPrefix:       APIPrefix,
		Nonce:           nonce,
	}
	if reply.Name == "" {
		reply.Name = "StockForge"
	}
	return json.Marshal(reply)
}

// CandidateURLs returns reachable base URLs, best match first. publicURL is
// preferred when it is not loopback; LAN interface addresses follow and are
// ordered so that the interface sharing the sender's subnet comes first.
func CandidateURLs(publicURL, bind string, senderIP net.IP) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	add := func(u string) {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		u = strings.TrimSuffix(u, APIPrefix)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}

	if pub := normalizePublicURL(publicURL); pub != "" && !isLoopbackURL(pub) {
		add(pub)
	}

	port := bindPort(bind)
	lan := interfaceURLs(bind, port, senderIP)
	for _, u := range lan {
		add(u)
	}
	if len(out) == 0 && len(lan) > 0 {
		add(lan[0])
	}
	return out
}

func normalizePublicURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	raw = strings.TrimRight(raw, "/")
	raw = strings.TrimSuffix(raw, APIPrefix)
	return raw
}

func isLoopbackURL(raw string) bool {
	host := raw
	if i := strings.Index(raw, "://"); i >= 0 {
		host = raw[i+3:]
	}
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func bindPort(bind string) int {
	_, port, err := net.SplitHostPort(strings.TrimSpace(bind))
	if err != nil {
		return 8080
	}
	var n int
	if _, err := fmt.Sscanf(port, "%d", &n); err != nil || n <= 0 {
		return 8080
	}
	return n
}

func bindHost(bind string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(bind))
	if err != nil {
		return ""
	}
	host = strings.Trim(host, "[]")
	if host == "" || host == "0.0.0.0" || host == "::" {
		return ""
	}
	return host
}

type lanAddr struct {
	ip      net.IP
	network *net.IPNet
}

func interfaceURLs(bind string, port int, senderIP net.IP) []string {
	scheme := "http"
	if explicit := bindHost(bind); explicit != "" {
		if ip := net.ParseIP(explicit); ip != nil && ip.IsLoopback() {
			// A loopback-only listener is not reachable from other LAN hosts.
			return nil
		}
		if ip := net.ParseIP(explicit); ip != nil {
			return []string{fmt.Sprintf("%s://%s:%d", scheme, ip.String(), port)}
		}
		return []string{fmt.Sprintf("%s://%s:%d", scheme, explicit, port)}
	}

	addrs := lanAddrs()
	sort.SliceStable(addrs, func(i, j int) bool {
		return subnetMatch(addrs[i], senderIP) && !subnetMatch(addrs[j], senderIP)
	})
	urls := make([]string, 0, len(addrs))
	for _, a := range addrs {
		urls = append(urls, fmt.Sprintf("%s://%s:%d", scheme, a.ip.String(), port))
	}
	return urls
}

func lanAddrs() []lanAddr {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	out := make([]lanAddr, 0, 4)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, lanAddr{ip: ip, network: ipNet})
		}
	}
	return out
}

func subnetMatch(a lanAddr, senderIP net.IP) bool {
	if a.network == nil || senderIP == nil {
		return false
	}
	return a.network.Contains(senderIP)
}
