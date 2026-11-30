package notify

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/httpx"
)

// wsConn adapts github.com/coder/websocket.Conn to the hub's tiny Conn
// interface.
type wsConn struct {
	conn *websocket.Conn
}

func (c *wsConn) Write(ctx context.Context, data []byte) error {
	return c.conn.Write(ctx, websocket.MessageText, data)
}

func (c *wsConn) Close() error {
	return c.conn.CloseNow()
}

// ServeWS accepts GET /api/v1/ws?ticket=... and subscribes the connection to
// the tenant/user fanout. The route must be mounted outside huma (MountRaw).
func (s *Service) ServeWS(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.hub == nil || s.tickets == nil {
		httpx.WriteError(w, r, apperr.Internal("WebSocket 通知服务未配置"))
		return
	}
	claims, err := s.tickets.Parse(r.URL.Query().Get("ticket"))
	if err != nil {
		httpx.WriteError(w, r, apperr.Unauthorized("WebSocket 票据无效或已过期"))
		return
	}

	opts := &websocket.AcceptOptions{}
	if len(s.origins) == 0 {
		// Native desktop/mobile clients usually omit Origin. When the operator
		// configures browser origins we enforce them instead.
		opts.InsecureSkipVerify = true
	} else {
		opts.OriginPatterns = append([]string(nil), s.origins...)
	}
	conn, err := websocket.Accept(w, r, opts)
	if err != nil {
		// Accept already wrote the HTTP error response.
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(1 << 20)

	sub := s.hub.Subscribe(claims.TenantID, claims.UserID, &wsConn{conn: conn})
	if sub == nil {
		_ = conn.Close(websocket.StatusInternalError, "subscribe failed")
		return
	}
	defer sub.Close()

	ctx := context.Background()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var msg struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(data, &msg) == nil && msg.Type == "ping" {
			sub.Send([]byte(`{"type":"pong"}`))
		}
	}
}

// MountRaw registers the raw WebSocket route outside huma. app.Build should
// call this after the chi router is created and the auth middleware is wired.
func MountRaw(router chi.Router, svc *Service) {
	if router == nil {
		return
	}
	router.Get("/api/v1/ws", svc.ServeWS)
}
