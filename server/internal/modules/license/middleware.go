package license

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/httpx"
)

type contextKey int

const clientContextKey contextKey = 1

// ClientFromContext returns the approved client attached by Middleware.
func ClientFromContext(ctx context.Context) *Client {
	client, _ := ctx.Value(clientContextKey).(*Client)
	return client
}

func withClient(ctx context.Context, client *Client) context.Context {
	return context.WithValue(ctx, clientContextKey, client)
}

// Middleware registers/touches the calling client and enforces client
// approval and license restrictions before the request reaches a handler.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The WebSocket handshake carries a short-lived ticket issued through
		// the authenticated HTTP path (which does pass this middleware), and
		// browsers/WebViews cannot always attach custom headers to it.
		if s == nil || s.disableGate || s.registry == nil ||
			!strings.HasPrefix(r.URL.Path, "/api/") ||
			r.URL.Path == "/api/v1/ws" {
			next.ServeHTTP(w, r)
			return
		}

		input, err := s.clientInput(r)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		client, err := s.resolveClient(r.Context(), input)
		if err != nil {
			s.logger.Error("register client failed", "error", err, "client_id", input.ClientID)
			httpx.WriteError(w, r, apperr.Internal("客户端注册失败"))
			return
		}

		switch client.Status {
		case ClientStatusBlocked:
			httpx.WriteError(w, r, apperr.New(apperr.CodeClientBlocked, "该客户端已被移除或拉黑，无法访问"))
			return
		case ClientStatusPending:
			httpx.WriteError(w, r, apperr.New(apperr.CodeClientPending, "该客户端尚未授信，请管理员在授权管理中授信"))
			return
		}

		ctx := withClient(r.Context(), client)
		r = r.WithContext(ctx)

		s.EnsureFresh(ctx)
		status := s.CurrentStatus()

		// A single-machine license only serves requests from the server host.
		if status.EditionKnown && status.Edition == "single" && !client.Loopback {
			httpx.WriteError(w, r, apperr.New(apperr.CodeSingleMachineOnly, "当前为单机版授权，仅允许在服务器本机访问"))
			return
		}
		// The mobile app is a separately licensed feature.
		if status.EditionKnown && client.Type == ClientTypeMobile && !status.MobileAllowed {
			httpx.WriteError(w, r, apperr.New(apperr.CodeMobileNotLicensed, "当前授权未开通手机 APP，无法连接"))
			return
		}
		if !status.Valid && !licenseExemptPath(r.URL.Path) {
			httpx.WriteError(w, r, licenseError(status))
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (s *Service) clientInput(r *http.Request) (RegisterInput, error) {
	ip := s.clientIP(r)
	loopback := s.isLocalIP(ip)

	clientID := strings.TrimSpace(r.Header.Get("X-Client-ID"))
	if clientID == "" {
		if loopback {
			clientID = ServerLocalClientID
		} else {
			return RegisterInput{}, apperr.New(apperr.CodeClientIDRequired, "客户端未携带唯一标识，无法建立连接")
		}
	}
	if !validClientID(clientID) {
		return RegisterInput{}, apperr.Validation("客户端唯一标识格式不正确")
	}

	clientType := NormalizeClientType(r.Header.Get("X-Client-Type"))
	name := sanitizeHeader(r.Header.Get("X-Client-Name"))
	if name == "" {
		name = sanitizeHeader(r.UserAgent())
	}
	return RegisterInput{
		TenantID:   s.tenantID,
		ClientID:   clientID,
		Type:       clientType,
		Name:       name,
		AppVersion: sanitizeHeader(r.Header.Get("X-Client-Version")),
		OS:         sanitizeHeader(r.Header.Get("X-Client-OS")),
		IP:         ip,
		Loopback:   loopback,
	}, nil
}

func (s *Service) clientIP(r *http.Request) string {
	if s.trustProxyHeaders {
		if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
			if first, _, ok := strings.Cut(forwarded, ","); ok {
				return strings.TrimSpace(first)
			}
			return forwarded
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

func isLoopbackIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	return ip != nil && ip.IsLoopback()
}

// isLocalIP treats loopback and any address assigned to this host as local.
// This lets a single-machine license work when the desktop connects through
// the server's LAN address instead of localhost.
func (s *Service) isLocalIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	_, ok := s.localIPs[ip.String()]
	return ok
}

func collectLocalIPs() map[string]struct{} {
	out := map[string]struct{}{"127.0.0.1": {}, "::1": {}}
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok {
			out[network.IP.String()] = struct{}{}
		}
	}
	return out
}

func validClientID(value string) bool {
	if len(value) < 4 || len(value) > 128 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_', r == '-', r == '.', r == ':':
		default:
			return false
		}
	}
	return true
}

func sanitizeHeader(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			continue
		}
		builder.WriteRune(r)
		if builder.Len() >= 128 {
			break
		}
	}
	return strings.TrimSpace(builder.String())
}

func licenseExemptPath(path string) bool {
	switch {
	case path == "/api/v1/auth/login",
		path == "/api/v1/auth/refresh",
		path == "/api/v1/auth/logout",
		path == "/api/v1/meta",
		path == "/api/v1/me",
		path == "/api/v1/me/capabilities":
		return true
	case strings.HasPrefix(path, "/api/v1/system/license"):
		return true
	default:
		return false
	}
}

func licenseError(status LicenseStatus) *apperr.Error {
	switch status.State {
	case StateExpired:
		return apperr.New(apperr.CodeLicenseExpired, "软件授权已过期，请导入新的授权文件")
	case StateNotYetValid:
		return apperr.New(apperr.CodeLicenseNotYetValid, "软件授权尚未生效，请检查服务器时间或授权文件")
	case StateMachineMismatch:
		return apperr.New(apperr.CodeLicenseMachineMismatch, "授权文件与当前服务器机器码不匹配，请重新申请授权")
	default:
		return apperr.New(apperr.CodeLicenseRequired, "请先在系统设置中导入授权文件")
	}
}

func (s *Service) resolveClient(ctx context.Context, input RegisterInput) (*Client, error) {
	now := s.now.Now()
	s.clientMu.Lock()
	cached, ok := s.clientCache[input.ClientID]
	s.clientMu.Unlock()
	if ok && now.Sub(cached.at) < s.clientCacheTTL {
		client := *cached.client
		client.Loopback = input.Loopback
		return &client, nil
	}
	client, err := s.registry.RegisterOrTouch(ctx, input)
	if err != nil {
		return nil, err
	}
	client.Loopback = input.Loopback
	s.clientMu.Lock()
	s.clientCache[input.ClientID] = cachedClient{client: client, at: now}
	s.clientMu.Unlock()
	return client, nil
}

func (s *Service) invalidateClient(clientID string) {
	s.clientMu.Lock()
	delete(s.clientCache, clientID)
	s.clientMu.Unlock()
}

func (s *Service) invalidateAllClients() {
	s.clientMu.Lock()
	s.clientCache = make(map[string]cachedClient)
	s.clientMu.Unlock()
}

// ListClients returns the registry with counts.
func (s *Service) ListClients(ctx context.Context, status, clientType string) (ClientList, error) {
	if s.registry == nil {
		return ClientList{Items: []ClientDTO{}}, nil
	}
	items, err := s.registry.List(ctx, s.tenantID, status, clientType)
	if err != nil {
		return ClientList{}, apperr.Internal("读取客户端列表失败").WithCause(err)
	}
	counts, err := s.registry.Counts(ctx, s.tenantID)
	if err != nil {
		return ClientList{}, apperr.Internal("读取客户端统计失败").WithCause(err)
	}
	out := make([]ClientDTO, 0, len(items))
	for index := range items {
		out = append(out, items[index].DTO())
	}
	return ClientList{Items: out, Counts: counts}, nil
}

// ApproveClient approves a pending client after enforcing the signed limits.
func (s *Service) ApproveClient(ctx context.Context, id, byUserID int64) (*Client, error) {
	if s.registry == nil {
		return nil, apperr.Internal("客户端注册表未配置")
	}
	client, err := s.registry.GetByID(ctx, s.tenantID, id)
	if err != nil {
		if err == ErrClientNotFound {
			return nil, apperr.NotFound("客户端不存在")
		}
		return nil, apperr.Internal("读取客户端失败").WithCause(err)
	}
	if client.Status == ClientStatusApproved {
		return client, nil
	}
	if client.Status == ClientStatusBlocked {
		return nil, apperr.Conflict("该客户端已被拉黑，请先恢复后再授信")
	}

	limits := s.Limits()
	mobileAllowed := s.MobileAllowed()
	limit := limits.DesktopClients
	if client.Type == ClientTypeMobile {
		if !mobileAllowed {
			return nil, apperr.Forbidden("当前授权未开通手机 APP，无法授信该客户端")
		}
		limit = limits.MobileClients
	}
	count, err := s.registry.CountApproved(ctx, s.tenantID, client.Type)
	if err != nil {
		return nil, apperr.Internal("统计已授信客户端失败").WithCause(err)
	}
	if count >= limit {
		return nil, apperr.New(apperr.CodeClientLimitReached,
			fmt.Sprintf("客户端数量已达到授权上限（%d）", limit))
	}

	updated, err := s.registry.Approve(ctx, s.tenantID, id, byUserID)
	if err != nil {
		return nil, apperr.Internal("授信客户端失败").WithCause(err)
	}
	s.invalidateClient(updated.ClientID)
	return updated, nil
}

// BlockClient revokes a client. The row stays so it cannot re-register.
func (s *Service) BlockClient(ctx context.Context, id, byUserID int64) (*Client, error) {
	if s.registry == nil {
		return nil, apperr.Internal("客户端注册表未配置")
	}
	updated, err := s.registry.Block(ctx, s.tenantID, id, byUserID)
	if err != nil {
		if err == ErrClientNotFound {
			return nil, apperr.NotFound("客户端不存在")
		}
		return nil, apperr.Internal("移除客户端失败").WithCause(err)
	}
	s.invalidateClient(updated.ClientID)
	return updated, nil
}

// RestoreClient puts a blocked client back into the pending queue.
func (s *Service) RestoreClient(ctx context.Context, id int64) (*Client, error) {
	if s.registry == nil {
		return nil, apperr.Internal("客户端注册表未配置")
	}
	updated, err := s.registry.Restore(ctx, s.tenantID, id)
	if err != nil {
		if err == ErrClientNotFound {
			return nil, apperr.NotFound("客户端不存在")
		}
		return nil, apperr.Internal("恢复客户端失败").WithCause(err)
	}
	s.invalidateClient(updated.ClientID)
	return updated, nil
}
