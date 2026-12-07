package masterdata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

// CourierDTO is one express/logistics company maintained by the tenant.
type CourierDTO struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Enabled bool   `json:"enabled"`
}

// CourierInput is the create/update payload.
type CourierInput struct {
	Code    string
	Name    string
	Phone   string
	Enabled *bool
}

func (s *Store) ListCouriers(ctx context.Context, tenantID int64, enabled *bool, page httpx.Pagination) ([]CourierDTO, int64, error) {
	where := "WHERE tenant_id = ? AND deleted_at IS NULL"
	args := []any{tenantID}
	if enabled != nil {
		where += " AND enabled = ?"
		args = append(args, boolToInt(*enabled))
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM md_courier "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count couriers: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, code, name, COALESCE(phone, ''), enabled
		FROM md_courier `+where+`
		ORDER BY enabled DESC, name, id
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list couriers: %w", err)
	}
	defer rows.Close()
	out := make([]CourierDTO, 0, page.PageSize)
	for rows.Next() {
		var (
			dto     CourierDTO
			enabled int
		)
		if err := rows.Scan(&dto.ID, &dto.Code, &dto.Name, &dto.Phone, &enabled); err != nil {
			return nil, 0, fmt.Errorf("scan courier: %w", err)
		}
		dto.Enabled = enabled == 1
		out = append(out, dto)
	}
	return out, total, rows.Err()
}

func (s *Store) GetCourier(ctx context.Context, tenantID, id int64) (*CourierDTO, error) {
	var (
		dto     CourierDTO
		enabled int
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, code, name, COALESCE(phone, ''), enabled
		FROM md_courier WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		tenantID, id).Scan(&dto.ID, &dto.Code, &dto.Name, &dto.Phone, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get courier: %w", err)
	}
	dto.Enabled = enabled == 1
	return &dto, nil
}

func (s *Store) CreateCourier(ctx context.Context, tenantID int64, in CourierInput) (*CourierDTO, error) {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	// A soft-deleted row still owns the unique (tenant_id, code) key. Revive it
	// so a deleted courier can be re-added instead of failing as a duplicate.
	var existingID int64
	var deletedAt sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		SELECT id, deleted_at FROM md_courier WHERE tenant_id = ? AND code = ?`,
		tenantID, in.Code).Scan(&existingID, &deletedAt)
	switch {
	case err == nil:
		if !deletedAt.Valid {
			return nil, ErrDuplicate
		}
		if _, err := s.db.ExecContext(ctx, `
			UPDATE md_courier SET name = ?, phone = ?, enabled = ?, deleted_at = NULL
			WHERE tenant_id = ? AND id = ?`,
			in.Name, nullString(in.Phone), boolToInt(enabled), tenantID, existingID); err != nil {
			return nil, mapStoreError(wrapDB(err, "revive courier"), "courier code already exists", "courier not found")
		}
		return s.GetCourier(ctx, tenantID, existingID)
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("find courier by code: %w", err)
	}

	id := s.ids.Next()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO md_courier (id, tenant_id, code, name, phone, enabled)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, tenantID, in.Code, in.Name, nullString(in.Phone), boolToInt(enabled)); err != nil {
		return nil, mapStoreError(wrapDB(err, "insert courier"), "courier code already exists", "courier not found")
	}
	return s.GetCourier(ctx, tenantID, id)
}

func (s *Store) UpdateCourier(ctx context.Context, tenantID, id int64, in CourierInput) (*CourierDTO, error) {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE md_courier SET code = ?, name = ?, phone = ?, enabled = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		in.Code, in.Name, nullString(in.Phone), boolToInt(enabled), tenantID, id)
	if err != nil {
		return nil, mapStoreError(wrapDB(err, "update courier"), "courier code already exists", "courier not found")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetCourier(ctx, tenantID, id)
}

func (s *Store) DeleteCourier(ctx context.Context, tenantID, id int64) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE md_courier SET deleted_at = ? WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		s.now.Now(), tenantID, id)
	if err != nil {
		return fmt.Errorf("delete courier: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) ListCouriers(ctx context.Context, tenantID int64, enabled *bool, page httpx.Pagination) ([]CourierDTO, int64, error) {
	return s.store.ListCouriers(ctx, tenantID, enabled, page)
}

func (s *Service) CreateCourier(ctx context.Context, tenantID int64, in CourierInput) (*CourierDTO, error) {
	if err := normalizeCourierInput(&in); err != nil {
		return nil, err
	}
	return s.store.CreateCourier(ctx, tenantID, in)
}

func (s *Service) UpdateCourier(ctx context.Context, tenantID, id int64, in CourierInput) (*CourierDTO, error) {
	if err := normalizeCourierInput(&in); err != nil {
		return nil, err
	}
	return s.store.UpdateCourier(ctx, tenantID, id, in)
}

func (s *Service) DeleteCourier(ctx context.Context, tenantID, id int64) error {
	return s.store.DeleteCourier(ctx, tenantID, id)
}

func normalizeCourierInput(in *CourierInput) error {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Phone = strings.TrimSpace(in.Phone)
	if in.Code == "" || in.Name == "" {
		return apperr.Validation("courier code and name are required")
	}
	if len([]rune(in.Code)) > 32 || len([]rune(in.Name)) > 64 || len([]rune(in.Phone)) > 32 {
		return apperr.Validation("courier code/name/phone is too long")
	}
	return nil
}

type courierListRequest struct {
	Enabled string `query:"enabled"`
	Page    string `query:"page"`
	Size    string `query:"page_size"`
}

type courierBody struct {
	Code    string `json:"code" required:"true"`
	Name    string `json:"name" required:"true"`
	Phone   string `json:"phone,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
}

type createCourierRequest struct{ Body courierBody }
type updateCourierRequest struct {
	ID   string `path:"id" required:"true"`
	Body courierBody
}
type courierIDRequest struct {
	ID string `path:"id" required:"true"`
}

func registerCouriers(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "masterdata.courier.list", Method: http.MethodGet, Path: "/api/v1/couriers",
		Summary: "List courier companies", Tags: []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.partner.view")},
	}, func(ctx context.Context, in *courierListRequest) (*httpx.List[CourierDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.Size)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		enabled, err := parseBoolQuery(in.Enabled)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListCouriers(ctx, tenantID, enabled, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.courier.create", Method: http.MethodPost, Path: "/api/v1/couriers",
		Summary: "Create a courier company", Tags: []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.partner.edit")},
	}, func(ctx context.Context, in *createCourierRequest) (*httpx.Item[CourierDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateCourier(ctx, tenantID, CourierInput{
			Code: in.Body.Code, Name: in.Body.Name, Phone: in.Body.Phone, Enabled: in.Body.Enabled,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.courier.update", Method: http.MethodPut, Path: "/api/v1/couriers/{id}",
		Summary: "Update a courier company", Tags: []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.partner.edit")},
	}, func(ctx context.Context, in *updateCourierRequest) (*httpx.Item[CourierDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateCourier(ctx, tenantID, id, CourierInput{
			Code: in.Body.Code, Name: in.Body.Name, Phone: in.Body.Phone, Enabled: in.Body.Enabled,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.courier.delete", Method: http.MethodDelete, Path: "/api/v1/couriers/{id}",
		Summary: "Delete a courier company", Tags: []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.partner.edit")},
	}, func(ctx context.Context, in *courierIDRequest) (*httpx.Item[map[string]bool], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteCourier(ctx, tenantID, id); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), map[string]bool{"deleted": true}), nil
	})
}
