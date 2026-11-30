package notify

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

const (
	hubSendBuffer = 64
	hubWriteGrace = 5 * time.Second
)

// Conn is the minimal WebSocket writer the hub needs. Tests provide fakes.
type Conn interface {
	Write(ctx context.Context, data []byte) error
	Close() error
}

// Message is the JSON envelope pushed over WebSocket.
type Message struct {
	Type string `json:"type"`
	Data any    `json:"data,omitempty"`
}

type outbound struct {
	Type string          `json:"type"`
	Data NotificationDTO `json:"data"`
}

// Hub maps tenant+user to live WebSocket subscriptions. Multiple devices per
// user are supported; a slow client is disconnected instead of blocking the
// publisher.
type Hub struct {
	mu     sync.RWMutex
	conns  map[int64]map[int64]map[uint64]*Subscription
	nextID atomic.Uint64
	logger *slog.Logger
}

// NewHub builds an empty hub.
func NewHub(logger *slog.Logger) *Hub {
	if logger == nil {
		logger = slog.Default()
	}
	return &Hub{conns: map[int64]map[int64]map[uint64]*Subscription{}, logger: logger}
}

// Subscription is one live connection.
type Subscription struct {
	hub    *Hub
	id     uint64
	tenant int64
	user   int64
	conn   Conn
	send   chan []byte
	done   chan struct{}
	once   sync.Once
}

// Subscribe registers a connection and starts its writer goroutine.
func (h *Hub) Subscribe(tenantID, userID int64, conn Conn) *Subscription {
	if h == nil || conn == nil || tenantID <= 0 || userID <= 0 {
		return nil
	}
	sub := &Subscription{
		hub:    h,
		id:     h.nextID.Add(1),
		tenant: tenantID,
		user:   userID,
		conn:   conn,
		send:   make(chan []byte, hubSendBuffer),
		done:   make(chan struct{}),
	}
	h.mu.Lock()
	users := h.conns[tenantID]
	if users == nil {
		users = map[int64]map[uint64]*Subscription{}
		h.conns[tenantID] = users
	}
	subs := users[userID]
	if subs == nil {
		subs = map[uint64]*Subscription{}
		users[userID] = subs
	}
	subs[sub.id] = sub
	h.mu.Unlock()

	go sub.writeLoop()
	return sub
}

// Send enqueues a pre-marshaled message. It never blocks; a full buffer closes
// the slow subscription.
func (s *Subscription) Send(data []byte) bool {
	if s == nil || len(data) == 0 {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
	}
	select {
	case s.send <- data:
		return true
	case <-s.done:
		return false
	default:
		s.Close()
		return false
	}
}

// Close unregisters and closes the connection exactly once.
func (s *Subscription) Close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		close(s.done)
		_ = s.conn.Close()
		if s.hub != nil {
			s.hub.remove(s.tenant, s.user, s.id)
		}
	})
}

func (h *Hub) remove(tenantID, userID int64, id uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	users := h.conns[tenantID]
	if users == nil {
		return
	}
	subs := users[userID]
	if subs == nil {
		return
	}
	delete(subs, id)
	if len(subs) == 0 {
		delete(users, userID)
	}
	if len(users) == 0 {
		delete(h.conns, tenantID)
	}
}

func (s *Subscription) writeLoop() {
	for {
		select {
		case <-s.done:
			return
		case data := <-s.send:
			ctx, cancel := context.WithTimeout(context.Background(), hubWriteGrace)
			err := s.conn.Write(ctx, data)
			cancel()
			if err != nil {
				s.hub.logger.Debug("notification websocket write failed",
					slog.Int64("tenant_id", s.tenant), slog.Int64("user_id", s.user),
					slog.String("error", err.Error()))
				s.Close()
				return
			}
		}
	}
}

// PublishNotification pushes one notification to every device of a user.
func (h *Hub) PublishNotification(tenantID, userID int64, n NotificationDTO) int {
	if h == nil {
		return 0
	}
	payload, err := json.Marshal(outbound{Type: "notification", Data: n})
	if err != nil {
		return 0
	}
	return h.PublishRaw(tenantID, userID, payload)
}

// PublishRaw pushes an already-marshaled message.
func (h *Hub) PublishRaw(tenantID, userID int64, data []byte) int {
	if h == nil {
		return 0
	}
	subs := h.snapshot(tenantID, userID)
	for _, sub := range subs {
		sub.Send(data)
	}
	return len(subs)
}

// Publish pushes a typed message.
func (h *Hub) Publish(tenantID, userID int64, msg Message) int {
	payload, err := json.Marshal(msg)
	if err != nil {
		return 0
	}
	return h.PublishRaw(tenantID, userID, payload)
}

// PingAll sends a JSON heartbeat to every live connection.
func (h *Hub) PingAll() int {
	if h == nil {
		return 0
	}
	payload := []byte(`{"type":"ping"}`)
	subs := h.all()
	for _, sub := range subs {
		sub.Send(payload)
	}
	return len(subs)
}

// StartPinger sends heartbeats until ctx is cancelled.
func (h *Hub) StartPinger(ctx context.Context, interval time.Duration) {
	if h == nil {
		return
	}
	if interval <= 0 {
		interval = 30 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.PingAll()
			}
		}
	}()
}

// Count returns the number of live subscriptions.
func (h *Hub) Count() int { return len(h.all()) }

// CloseAll disconnects every subscription (server shutdown).
func (h *Hub) CloseAll() {
	for _, sub := range h.all() {
		sub.Close()
	}
}

func (h *Hub) snapshot(tenantID, userID int64) []*Subscription {
	h.mu.RLock()
	defer h.mu.RUnlock()
	users := h.conns[tenantID]
	if users == nil {
		return nil
	}
	subs := users[userID]
	out := make([]*Subscription, 0, len(subs))
	for _, sub := range subs {
		out = append(out, sub)
	}
	return out
}

func (h *Hub) all() []*Subscription {
	if h == nil {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	var out []*Subscription
	for _, users := range h.conns {
		for _, subs := range users {
			for _, sub := range subs {
				out = append(out, sub)
			}
		}
	}
	return out
}
