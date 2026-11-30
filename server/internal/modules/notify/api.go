package notify

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type notificationListRequest struct {
	Page     string `query:"page" doc:"Page number (default 1)"`
	PageSize string `query:"page_size" doc:"Page size (default 20, max 200)"`
	Unread   bool   `query:"unread" doc:"Only return unread notifications"`
}

type notificationIDRequest struct {
	ID string `path:"id" required:"true" doc:"Notification id"`
}

type ruleUpdateRequest struct {
	EventKey string `path:"eventKey" required:"true" doc:"Event key, e.g. biz_document.APPROVE"`
	Body     struct {
		RecordEnabled    bool       `json:"record_enabled" doc:"Record matching audit rows as events"`
		BroadcastEnabled bool       `json:"broadcast_enabled" doc:"Create notifications for the resolved recipients"`
		Recipients       Recipients `json:"recipients" doc:"{all:true} or {user_ids:[\"1\",\"2\"]}"`
		Channels         []string   `json:"channels" doc:"Channel codes, e.g. [\"inapp\"]"`
		TitleTemplate    string     `json:"title_template,omitempty" doc:"Supports {{doc_no}}, {{partner_name}}, {{actor_name}} ..."`
		BodyTemplate     string     `json:"body_template,omitempty"`
		Severity         string     `json:"severity,omitempty" doc:"INFO / SUCCESS / WARNING / ERROR / CRITICAL"`
	}
}

type channelUpdateRequest struct {
	Code string `path:"code" required:"true" doc:"Channel code, e.g. inapp"`
	Body struct {
		Name    string         `json:"name,omitempty"`
		Enabled bool           `json:"enabled"`
		Config  map[string]any `json:"config,omitempty" doc:"Provider settings; secret values returned as ****** must be echoed back to keep them"`
	}
}

type eventListRequest struct {
	Page       string `query:"page" doc:"Page number (default 1)"`
	PageSize   string `query:"page_size" doc:"Page size (default 20, max 200)"`
	EventKey   string `query:"event_key"`
	EntityType string `query:"entity_type"`
	Action     string `query:"action"`
	ActorID    string `query:"actor_id"`
}

// Register mounts the notification-centre HTTP API. A nil service still
// registers routes so --dump-openapi works without a database.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "system.notification.ws_ticket",
		Method:      http.MethodPost,
		Path:        "/api/v1/ws-ticket",
		Summary:     "Issue a short-lived WebSocket ticket",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[TicketDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		ticket, err := svc.IssueTicket(ac.TenantID, ac.UserID)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *ticket), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/notifications",
		Summary:     "List the current user's notifications",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *notificationListRequest) (*httpx.List[NotificationDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		page, err := parsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		items, total, err := svc.Notifications(ctx, ac.TenantID, ac.UserID, in.Unread, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.unread_count",
		Method:      http.MethodGet,
		Path:        "/api/v1/notifications/unread-count",
		Summary:     "Count the current user's unread notifications",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[UnreadCountDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		count, err := svc.UnreadCount(ctx, ac.TenantID, ac.UserID)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), UnreadCountDTO{Count: count}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.read_all",
		Method:      http.MethodPost,
		Path:        "/api/v1/notifications/read-all",
		Summary:     "Mark all notifications read for the current user",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[ReadAllDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		updated, err := svc.MarkAllRead(ctx, ac.TenantID, ac.UserID)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), ReadAllDTO{Updated: updated}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.read",
		Method:      http.MethodPost,
		Path:        "/api/v1/notifications/{id}/read",
		Summary:     "Mark one notification read",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *notificationIDRequest) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		if err := svc.MarkRead(ctx, ac.TenantID, ac.UserID, id); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.rules.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/notification-rules",
		Summary:     "List the event catalog merged with tenant rules",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermManage)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[RuleListDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.Rules(ctx, ac.TenantID)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.rules.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/notification-rules/{eventKey}",
		Summary:     "Update one event rule",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermManage)},
	}, func(ctx context.Context, in *ruleUpdateRequest) (*httpx.Item[RuleDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateRule(ctx, ac.TenantID, in.EventKey, RuleUpdate{
			RecordEnabled:    in.Body.RecordEnabled,
			BroadcastEnabled: in.Body.BroadcastEnabled,
			Recipients:       in.Body.Recipients,
			Channels:         in.Body.Channels,
			TitleTemplate:    in.Body.TitleTemplate,
			BodyTemplate:     in.Body.BodyTemplate,
			Severity:         in.Body.Severity,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.channels.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/notification-channels",
		Summary:     "List notification channels (secrets masked)",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermManage)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.List[ChannelDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		items, err := svc.Channels(ctx, ac.TenantID)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, httpx.DefaultPagination(), int64(len(items))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.channels.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/notification-channels/{code}",
		Summary:     "Update a notification channel",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermManage)},
	}, func(ctx context.Context, in *channelUpdateRequest) (*httpx.Item[ChannelDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateChannel(ctx, ac.TenantID, in.Code, ChannelUpdate{
			Name: in.Body.Name, Enabled: in.Body.Enabled, Config: in.Body.Config,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.notification.events.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/notification-events",
		Summary:     "List recorded notification events",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermManage)},
	}, func(ctx context.Context, in *eventListRequest) (*httpx.List[EventDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("通知服务未配置")
		}
		ac, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		page, err := parsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		actorID := int64(0)
		if strings.TrimSpace(in.ActorID) != "" {
			actorID, err = parseID(in.ActorID, "actor_id")
			if err != nil {
				return nil, err
			}
		}
		items, total, err := svc.Events(ctx, ac.TenantID, EventFilter{
			EventKey: in.EventKey, EntityType: in.EntityType,
			Action: in.Action, ActorID: actorID,
		}, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})
}

func caller(ctx context.Context) (*authx.AuthContext, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	return ac, nil
}

func parsePagination(pageRaw, sizeRaw string) (httpx.Pagination, error) {
	return httpx.ParsePagination(pageRaw, sizeRaw)
}

func parseID(raw, field string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation(field + " 必须是正整数")
	}
	return id, nil
}
