package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type fakeConn struct {
	mu     sync.Mutex
	writes [][]byte
	ch     chan []byte
	block  chan struct{}
	closed chan struct{}
	once   sync.Once
}

func newFakeConn(buffer int) *fakeConn {
	return &fakeConn{ch: make(chan []byte, buffer), closed: make(chan struct{})}
}

func (c *fakeConn) Write(ctx context.Context, data []byte) error {
	if c.block != nil {
		select {
		case <-c.block:
		case <-ctx.Done():
			return ctx.Err()
		case <-c.closed:
			return context.Canceled
		}
	}
	c.mu.Lock()
	c.writes = append(c.writes, append([]byte(nil), data...))
	c.mu.Unlock()
	if c.ch != nil {
		select {
		case c.ch <- append([]byte(nil), data...):
		default:
		}
	}
	return nil
}

func (c *fakeConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *fakeConn) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.writes)
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func waitMessage(t *testing.T, ch <-chan []byte) []byte {
	t.Helper()
	select {
	case data := <-ch:
		return data
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for websocket message")
		return nil
	}
}

func TestHubFanoutByTenantAndUser(t *testing.T) {
	hub := NewHub(discardLogger())
	phone := newFakeConn(4)
	desktop := newFakeConn(4)
	otherUser := newFakeConn(4)
	otherTenant := newFakeConn(4)
	sub1 := hub.Subscribe(1, 7, phone)
	sub2 := hub.Subscribe(1, 7, desktop)
	sub3 := hub.Subscribe(1, 8, otherUser)
	sub4 := hub.Subscribe(2, 7, otherTenant)
	defer sub1.Close()
	defer sub2.Close()
	defer sub3.Close()
	defer sub4.Close()

	n := NotificationDTO{ID: "10", Title: "采购入库已审核", Body: "单号 CG-1", Severity: SeveritySuccess, Unread: true}
	if got := hub.PublishNotification(1, 7, n); got != 2 {
		t.Fatalf("publish count = %d, want 2", got)
	}
	for _, conn := range []*fakeConn{phone, desktop} {
		var msg struct {
			Type string          `json:"type"`
			Data NotificationDTO `json:"data"`
		}
		if err := json.Unmarshal(waitMessage(t, conn.ch), &msg); err != nil {
			t.Fatalf("decode message: %v", err)
		}
		if msg.Type != "notification" || msg.Data.ID != "10" {
			t.Fatalf("message = %+v", msg)
		}
	}
	select {
	case data := <-otherUser.ch:
		t.Fatalf("other user received %s", data)
	case data := <-otherTenant.ch:
		t.Fatalf("other tenant received %s", data)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestHubPingMessage(t *testing.T) {
	hub := NewHub(discardLogger())
	conn := newFakeConn(4)
	sub := hub.Subscribe(1, 1, conn)
	defer sub.Close()
	if got := hub.PingAll(); got != 1 {
		t.Fatalf("ping count = %d", got)
	}
	data := waitMessage(t, conn.ch)
	var msg Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("decode ping: %v", err)
	}
	if msg.Type != "ping" {
		t.Fatalf("ping type = %q", msg.Type)
	}
}

func TestHubSlowClientIsDroppedWithoutPanic(t *testing.T) {
	hub := NewHub(discardLogger())
	conn := newFakeConn(0)
	conn.block = make(chan struct{})
	sub := hub.Subscribe(1, 1, conn)
	if sub == nil {
		t.Fatal("nil subscription")
	}
	for i := 0; i < hubSendBuffer+50; i++ {
		sub.Send([]byte(`{"type":"ping"}`))
	}
	select {
	case <-conn.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("slow client was not disconnected")
	}
	if sub.Send([]byte(`{"type":"ping"}`)) {
		t.Fatal("send after close succeeded")
	}
	close(conn.block)
	sub.Close()
	hub.CloseAll()
}

func TestHubCloseIsIdempotent(t *testing.T) {
	hub := NewHub(discardLogger())
	conn := newFakeConn(1)
	sub := hub.Subscribe(1, 1, conn)
	sub.Close()
	sub.Close()
	hub.CloseAll()
	if hub.Count() != 0 {
		t.Fatalf("count = %d", hub.Count())
	}
}
