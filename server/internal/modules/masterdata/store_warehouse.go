package masterdata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/httpx"
)

// ListWarehouses returns warehouses filtered by the optional data scope.
func (s *Store) ListWarehouses(ctx context.Context, tenantID int64, warehouseIDs []string, restricted bool, page httpx.Pagination) ([]WarehouseDTO, int64, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL"}
	args := []any{tenantID}
	appendInClause(&where, &args, "id", warehouseIDs, restricted)
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM md_warehouse"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count warehouses: %w", err)
	}

	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, code, name, address, is_default, enabled
		FROM md_warehouse`+whereSQL+`
		ORDER BY is_default DESC, code
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list warehouses: %w", err)
	}
	defer rows.Close()
	out := make([]WarehouseDTO, 0, page.PageSize)
	for rows.Next() {
		dto, err := scanWarehouse(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, dto)
	}
	return out, total, rows.Err()
}

// GetWarehouse loads one warehouse, or ErrNotFound.
func (s *Store) GetWarehouse(ctx context.Context, tenantID, id int64) (*WarehouseDTO, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, code, name, address, is_default, enabled
		FROM md_warehouse
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id)
	dto, err := scanWarehouse(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

// CreateWarehouse inserts a warehouse and appends an audit row.
func (s *Store) CreateWarehouse(ctx context.Context, actor audit.Actor, in WarehouseInput) (*WarehouseDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create warehouse: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	isDefault := in.IsDefault != nil && *in.IsDefault
	id := s.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_warehouse (id, tenant_id, code, name, address, is_default, enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, actor.TenantID, in.Code, in.Name, nullString(in.Address), boolToInt(isDefault), boolToInt(enabled),
	); err != nil {
		return nil, wrapDB(err, "insert warehouse")
	}
	if isDefault {
		if err := clearDefaultWarehouse(ctx, tx, actor.TenantID, id); err != nil {
			return nil, err
		}
	}
	dto := &WarehouseDTO{
		ID:        idString(id),
		Code:      in.Code,
		Name:      in.Name,
		Address:   stringPtrOrNil(in.Address),
		IsDefault: isDefault,
		Enabled:   enabled,
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "md_warehouse", EntityID: id, After: dto,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create warehouse: %w", err)
	}
	return dto, nil
}

// UpdateWarehouse updates a warehouse and appends an audit row.
func (s *Store) UpdateWarehouse(ctx context.Context, actor audit.Actor, id int64, before *WarehouseDTO, in WarehouseInput) (*WarehouseDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update warehouse: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		isDefault any
		enabled   any
	)
	if in.IsDefault != nil {
		isDefault = boolToInt(*in.IsDefault)
	}
	if in.Enabled != nil {
		enabled = boolToInt(*in.Enabled)
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE md_warehouse
		SET code = ?, name = ?, address = ?,
		    is_default = COALESCE(?, is_default),
		    enabled = COALESCE(?, enabled)
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		in.Code, in.Name, nullString(in.Address), isDefault, enabled, actor.TenantID, id)
	if err != nil {
		return nil, wrapDB(err, "update warehouse")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	if in.IsDefault != nil && *in.IsDefault {
		if err := clearDefaultWarehouse(ctx, tx, actor.TenantID, id); err != nil {
			return nil, err
		}
	}
	after, err := getWarehouseTx(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "md_warehouse", EntityID: id, Before: before, After: after,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update warehouse: %w", err)
	}
	return after, nil
}

func getWarehouseTx(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*WarehouseDTO, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT id, code, name, address, is_default, enabled
		FROM md_warehouse
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id)
	dto, err := scanWarehouse(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

func clearDefaultWarehouse(ctx context.Context, tx *sql.Tx, tenantID, keepID int64) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE md_warehouse SET is_default = 0
		WHERE tenant_id = ? AND id <> ? AND is_default = 1 AND deleted_at IS NULL`,
		tenantID, keepID); err != nil {
		return fmt.Errorf("clear default warehouse: %w", err)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanWarehouse(row scanner) (WarehouseDTO, error) {
	var (
		id        int64
		code      string
		name      string
		address   sql.NullString
		isDefault int
		enabled   int
	)
	if err := row.Scan(&id, &code, &name, &address, &isDefault, &enabled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return WarehouseDTO{}, sql.ErrNoRows
		}
		return WarehouseDTO{}, fmt.Errorf("scan warehouse: %w", err)
	}
	return WarehouseDTO{
		ID:        idString(id),
		Code:      code,
		Name:      name,
		Address:   strPtr(address),
		IsDefault: isDefault == 1,
		Enabled:   enabled == 1,
	}, nil
}

func stringPtrOrNil(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}
