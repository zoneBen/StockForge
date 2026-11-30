package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestServeWSUpgradeAndTicketAuth(t *testing.T) {
	svc := newTestService(newFakeRepo())
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/ws", svc.ServeWS)
	server := httptest.NewServer(mux)
	defer server.Close()

	// Invalid ticket: the handshake must fail with 401.
	badURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws?ticket=bad"
	if _, resp, err := websocket.Dial(context.Background(), badURL, nil); err == nil {
		t.Fatal("invalid ticket accepted")
	} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid ticket status = %v", resp)
	}

	ticket, err := svc.IssueTicket(1, 7)
	if err != nil {
		t.Fatalf("ticket: %v", err)
	}
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") +
		"/api/v1/ws?ticket=" + url.QueryEscape(ticket.Ticket)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	deadline := time.Now().Add(2 * time.Second)
	for svc.Hub().Count() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if svc.Hub().Count() != 1 {
		t.Fatalf("hub subscriptions = %d", svc.Hub().Count())
	}

	svc.Hub().PublishNotification(1, 7, NotificationDTO{ID: "42", Title: "标题", Body: "内容", Unread: true})
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var msg struct {
		Type string          `json:"type"`
		Data NotificationDTO `json:"data"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if msg.Type != "notification" || msg.Data.ID != "42" {
		t.Fatalf("message = %+v", msg)
	}

	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	_, pong, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read pong: %v", err)
	}
	if !strings.Contains(string(pong), `"pong"`) {
		t.Fatalf("pong = %s", pong)
	}
}
