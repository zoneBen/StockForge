package manufacturing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/idgen"
)

// Store owns manufacturing SQL. It never writes inventory or document tables
// directly; postings and biz_document rows are created by the service inside
// one transaction.
type Store struct {
	db  *sql.DB
	ids *idgen.Generator
	now clock.Clock
}

// NewStore builds a manufacturing store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now}
}

func (s *Store) nextID() int64 { return s.ids.Next() }

/* ------------------------------------------------------------------ */
/* BOM                                                                */
/* ------------------------------------------------------------------ */

// ListBOM returns headers with line/operation counts.
func (s *Store) ListBOM(ctx context.Context, tenantID int64, f BOMListFilter) ([]BOM, error) {
	where := []string{"b.tenant_id = ?", "b.deleted_at IS NULL"}
	args := []any{tenantID}
	if f.ProductID > 0 {
		where = append(where, "b.product_id = ?")
		args = append(args, f.ProductID)
	}
	if f.Status != "" {
		where = append(where, "b.status = ?")
		args = append(args, f.Status)
	}
	if f.Q != "" {
		where = append(where, "(p.code LIKE ? OR p.name LIKE ? OR b.name LIKE ? OR b.version LIKE ?)")
		like := "%" + f.Q + "%"
		args = append(args, like, like, like, like)
	}
	if f.ComponentID > 0 {
		where = append(where, `EXISTS (
			SELECT 1 FROM mfg_bom_line bl
			WHERE bl.bom_id = b.id AND bl.component_product_id = ?)`)
		args = append(args, f.ComponentID)
	}
	query := `
		SELECT b.id, b.tenant_id, b.product_id, p.code, p.name, p.product_type,
		       b.version, b.name, b.base_qty, b.status, b.effective_from, b.effective_to,
		       COALESCE(b.remark, ''), b.created_by, b.created_at, b.updated_at, b.version_no,
		       (SELECT COUNT(*) FROM mfg_bom_line bl WHERE bl.bom_id = b.id),
		       (SELECT COUNT(*) FROM mfg_bom_operation bo WHERE bo.bom_id = b.id)
		FROM mfg_bom b
		JOIN md_product p ON p.id = b.product_id AND p.tenant_id = b.tenant_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY b.updated_at DESC, b.id DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list BOM: %w", err)
	}
	defer rows.Close()

	out := make([]BOM, 0)
	for rows.Next() {
		var (
			b                  BOM
			baseQty            string
			effectiveFrom      sql.NullTime
			effectiveTo        sql.NullTime
			lineCount, opCount int
		)
		if err := rows.Scan(&b.ID, &b.TenantID, &b.ProductID, &b.ProductCode, &b.ProductName,
			&b.ProductType, &b.Version, &b.Name, &baseQty, &b.Status,
			&effectiveFrom, &effectiveTo, &b.Remark, &b.CreatedBy, &b.CreatedAt, &b.UpdatedAt,
			&b.VersionNo, &lineCount, &opCount); err != nil {
			return nil, fmt.Errorf("scan BOM: %w", err)
		}
		value, err := dec.FromDB(baseQty)
		if err != nil {
			return nil, err
		}
		b.BaseQty = value
		b.EffectiveFrom = nullTimePtr(effectiveFrom)
		b.EffectiveTo = nullTimePtr(effectiveTo)
		b.LineCount = lineCount
		b.OperationCount = opCount
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list BOM rows: %w", err)
	}
	return out, nil
}

// GetBOM loads one BOM with lines and operations, including product/unit names.
func (s *Store) GetBOM(ctx context.Context, tenantID, id int64) (*BOM, error) {
	var (
		b             BOM
		baseQty       string
		effectiveFrom sql.NullTime
		effectiveTo   sql.NullTime
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT b.id, b.tenant_id, b.product_id, p.code, p.name, p.product_type,
		       b.version, b.name, b.base_qty, b.status, b.effective_from, b.effective_to,
		       COALESCE(b.remark, ''), b.created_by, b.created_at, b.updated_at, b.version_no
		FROM mfg_bom b
		JOIN md_product p ON p.id = b.product_id AND p.tenant_id = b.tenant_id
		WHERE b.tenant_id = ? AND b.id = ? AND b.deleted_at IS NULL`,
		tenantID, id).Scan(&b.ID, &b.TenantID, &b.ProductID, &b.ProductCode, &b.ProductName,
		&b.ProductType, &b.Version, &b.Name, &baseQty, &b.Status, &effectiveFrom,
		&effectiveTo, &b.Remark, &b.CreatedBy, &b.CreatedAt, &b.UpdatedAt, &b.VersionNo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get BOM: %w", err)
	}
	value, err := dec.FromDB(baseQty)
	if err != nil {
		return nil, err
	}
	b.BaseQty = value
	b.EffectiveFrom = nullTimePtr(effectiveFrom)
	b.EffectiveTo = nullTimePtr(effectiveTo)

	lines, err := s.loadBOMLines(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	ops, err := s.loadBOMOperations(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	b.Lines = lines
	b.Operations = ops
	return &b, nil
}

func (s *Store) loadBOMLines(ctx context.Context, tenantID, bomID int64) ([]BOMLine, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.tenant_id, l.bom_id, l.line_no, l.component_product_id,
		       p.code, p.name, COALESCE(p.spec, ''), l.component_sku_id, l.unit_id,
		       u.name, l.qty_per, l.scrap_rate, l.is_optional,
		       COALESCE(l.substitute_group, ''), COALESCE(l.remark, ''),
		       COALESCE(sk.purchase_price, 0)
		FROM mfg_bom_line l
		JOIN md_product p ON p.id = l.component_product_id AND p.tenant_id = l.tenant_id
		JOIN md_unit u ON u.id = l.unit_id AND u.tenant_id = l.tenant_id
		LEFT JOIN md_product_sku sk ON sk.id = l.component_sku_id AND sk.tenant_id = l.tenant_id
		WHERE l.tenant_id = ? AND l.bom_id = ?
		ORDER BY l.line_no, l.id`, tenantID, bomID)
	if err != nil {
		return nil, fmt.Errorf("load BOM lines: %w", err)
	}
	defer rows.Close()
	out := make([]BOMLine, 0)
	for rows.Next() {
		var (
			line      BOMLine
			qtyPer    string
			scrapRate string
			purchase  string
		)
		if err := rows.Scan(&line.ID, &line.TenantID, &line.BOMID, &line.LineNo, &line.ProductID,
			&line.ProductCode, &line.ProductName, &line.Spec, &line.SKUID, &line.UnitID,
			&line.UnitName, &qtyPer, &scrapRate, &line.IsOptional, &line.SubstituteGrp,
			&line.Remark, &purchase); err != nil {
			return nil, fmt.Errorf("scan BOM line: %w", err)
		}
		if line.QtyPer, err = dec.FromDB(qtyPer); err != nil {
			return nil, err
		}
		if line.ScrapRate, err = dec.FromDB(scrapRate); err != nil {
			return nil, err
		}
		if line.PurchasePrice, err = dec.FromDB(purchase); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("BOM line rows: %w", err)
	}
	return out, nil
}

func (s *Store) loadBOMOperations(ctx context.Context, tenantID, bomID int64) ([]BOMOperation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, bom_id, seq_no, operation_type, name,
		       COALESCE(work_center, ''), setup_minutes, run_minutes, cost_mode,
		       cost_rate, COALESCE(remark, '')
		FROM mfg_bom_operation
		WHERE tenant_id = ? AND bom_id = ?
		ORDER BY seq_no, id`, tenantID, bomID)
	if err != nil {
		return nil, fmt.Errorf("load BOM operations: %w", err)
	}
	defer rows.Close()
	out := make([]BOMOperation, 0)
	for rows.Next() {
		var (
			op       BOMOperation
			setup    string
			run      string
			costRate string
		)
		if err := rows.Scan(&op.ID, &op.TenantID, &op.BOMID, &op.SeqNo, &op.OperationType,
			&op.Name, &op.WorkCenter, &setup, &run, &op.CostMode, &costRate, &op.Remark); err != nil {
			return nil, fmt.Errorf("scan BOM operation: %w", err)
		}
		if op.SetupMinutes, err = dec.FromDB(setup); err != nil {
			return nil, err
		}
		if op.RunMinutes, err = dec.FromDB(run); err != nil {
			return nil, err
		}
		if op.CostRate, err = dec.FromDB(costRate); err != nil {
			return nil, err
		}
		out = append(out, op)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("BOM operation rows: %w", err)
	}
	return out, nil
}

// InsertBOM inserts the header and children.
func (s *Store) InsertBOM(ctx context.Context, tx *sql.Tx, b *BOM) error {
	id := s.nextID()
	b.ID = id
	if b.VersionNo == 0 {
		b.VersionNo = 1
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO mfg_bom
		    (id, tenant_id, product_id, version, name, base_qty, status,
		     effective_from, effective_to, remark, created_by, version_no)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.TenantID, b.ProductID, b.Version, b.Name, dec.FormatQty(b.BaseQty),
		b.Status, dateValue(b.EffectiveFrom), dateValue(b.EffectiveTo), nullString(b.Remark),
		b.CreatedBy, b.VersionNo)
	if err != nil {
		return fmt.Errorf("insert BOM: %w", err)
	}
	return s.replaceBOMChildren(ctx, tx, b)
}

// UpdateBOM replaces a draft BOM's children and bumps version_no. Affected
// rows are checked for optimistic locking and DRAFT status.
func (s *Store) UpdateBOM(ctx context.Context, tx *sql.Tx, b *BOM) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE mfg_bom
		SET name = ?, base_qty = ?, effective_from = ?, effective_to = ?, remark = ?,
		    version_no = version_no + 1
		WHERE tenant_id = ? AND id = ? AND status = 'DRAFT' AND version_no = ?
		  AND deleted_at IS NULL`,
		b.Name, dec.FormatQty(b.BaseQty), dateValue(b.EffectiveFrom), dateValue(b.EffectiveTo),
		nullString(b.Remark), b.TenantID, b.ID, b.VersionNo)
	if err != nil {
		return fmt.Errorf("update BOM: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errBOMStale
	}
	b.VersionNo++
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM mfg_bom_line WHERE tenant_id = ? AND bom_id = ?`, b.TenantID, b.ID); err != nil {
		return fmt.Errorf("clear BOM lines: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM mfg_bom_operation WHERE tenant_id = ? AND bom_id = ?`, b.TenantID, b.ID); err != nil {
		return fmt.Errorf("clear BOM operations: %w", err)
	}
	return s.replaceBOMChildren(ctx, tx, b)
}

func (s *Store) replaceBOMChildren(ctx context.Context, tx *sql.Tx, b *BOM) error {
	for i := range b.Lines {
		line := &b.Lines[i]
		line.ID = s.nextID()
		line.TenantID = b.TenantID
		line.BOMID = b.ID
		if line.LineNo <= 0 {
			line.LineNo = i + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO mfg_bom_line
			    (id, tenant_id, bom_id, line_no, component_product_id, component_sku_id,
			     unit_id, qty_per, scrap_rate, is_optional, substitute_group, remark)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			line.ID, line.TenantID, line.BOMID, line.LineNo, line.ProductID,
			nullableID(line.SKUID), line.UnitID, dec.FormatQty(line.QtyPer),
			dec.Format(line.ScrapRate, 4), line.IsOptional, nullString(line.SubstituteGrp),
			nullString(line.Remark)); err != nil {
			return fmt.Errorf("insert BOM line: %w", err)
		}
	}
	for i := range b.Operations {
		op := &b.Operations[i]
		op.ID = s.nextID()
		op.TenantID = b.TenantID
		op.BOMID = b.ID
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO mfg_bom_operation
			    (id, tenant_id, bom_id, seq_no, operation_type, name, work_center,
			     setup_minutes, run_minutes, cost_mode, cost_rate, remark)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			op.ID, op.TenantID, op.BOMID, op.SeqNo, op.OperationType, op.Name,
			nullString(op.WorkCenter), dec.FormatQty(op.SetupMinutes),
			dec.FormatQty(op.RunMinutes), op.CostMode, dec.FormatCost(op.CostRate),
			nullString(op.Remark)); err != nil {
			return fmt.Errorf("insert BOM operation: %w", err)
		}
	}
	return nil
}

// SetBOMStatus changes a BOM status with optimistic locking.
func (s *Store) SetBOMStatus(ctx context.Context, tx *sql.Tx, tenantID, id int64, status string, versionNo int) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE mfg_bom SET status = ?, version_no = version_no + 1
		WHERE tenant_id = ? AND id = ? AND version_no = ? AND deleted_at IS NULL`,
		status, tenantID, id, versionNo)
	if err != nil {
		return fmt.Errorf("set BOM status: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errBOMStale
	}
	return nil
}

// DeactivateOtherActive versions of the same product.
func (s *Store) DeactivateOtherActive(ctx context.Context, tx *sql.Tx, tenantID, productID, keepID int64) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE mfg_bom SET status = 'INACTIVE', version_no = version_no + 1
		WHERE tenant_id = ? AND product_id = ? AND id <> ? AND status = 'ACTIVE'
		  AND deleted_at IS NULL`, tenantID, productID, keepID)
	if err != nil {
		return fmt.Errorf("deactivate other BOM versions: %w", err)
	}
	return nil
}

// ActiveBOM returns the active BOM for a product.
func (s *Store) ActiveBOM(ctx context.Context, tenantID, productID int64) (*BOM, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		SELECT id FROM mfg_bom
		WHERE tenant_id = ? AND product_id = ? AND status = 'ACTIVE' AND deleted_at IS NULL
		ORDER BY updated_at DESC LIMIT 1`, tenantID, productID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find active BOM: %w", err)
	}
	return s.GetBOM(ctx, tenantID, id)
}

// ReverseUsage lists active BOMs consuming a component.
func (s *Store) ReverseUsage(ctx context.Context, tenantID, componentID int64) ([]ReverseUsageDTO, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.product_id, p.code, p.name, b.version, l.qty_per, l.scrap_rate, b.base_qty
		FROM mfg_bom_line l
		JOIN mfg_bom b ON b.id = l.bom_id AND b.tenant_id = l.tenant_id
		JOIN md_product p ON p.id = b.product_id AND p.tenant_id = b.tenant_id
		WHERE l.tenant_id = ? AND l.component_product_id = ?
		  AND b.status = 'ACTIVE' AND b.deleted_at IS NULL
		ORDER BY p.name, b.version`, tenantID, componentID)
	if err != nil {
		return nil, fmt.Errorf("BOM reverse usage: %w", err)
	}
	defer rows.Close()
	out := make([]ReverseUsageDTO, 0)
	for rows.Next() {
		var (
			row       ReverseUsageDTO
			bomID     int64
			productID int64
			qtyPer    string
			scrapRate string
			baseQty   string
		)
		if err := rows.Scan(&bomID, &productID, &row.ProductCode, &row.ProductName,
			&row.Version, &qtyPer, &scrapRate, &baseQty); err != nil {
			return nil, fmt.Errorf("scan BOM usage: %w", err)
		}
		qty, err := dec.FromDB(qtyPer)
		if err != nil {
			return nil, err
		}
		rate, err := dec.FromDB(scrapRate)
		if err != nil {
			return nil, err
		}
		base, err := dec.FromDB(baseQty)
		if err != nil {
			return nil, err
		}
		row.BOMID = idString(bomID)
		row.ProductID = idString(productID)
		row.QtyPer = dec.FormatQty(qty)
		row.ScrapRate = dec.Format(rate, 4)
		row.BaseQty = dec.FormatQty(base)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("BOM usage rows: %w", err)
	}
	return out, nil
}

// ComponentIDsForProduct returns components used by any non-deleted BOM of a
// product. Used for cycle detection before saving a BOM.
func (s *Store) ComponentIDsForProduct(ctx context.Context, tenantID, productID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT l.component_product_id
		FROM mfg_bom_line l
		JOIN mfg_bom b ON b.id = l.bom_id AND b.tenant_id = l.tenant_id
		WHERE l.tenant_id = ? AND b.product_id = ? AND b.deleted_at IS NULL`,
		tenantID, productID)
	if err != nil {
		return nil, fmt.Errorf("component ids: %w", err)
	}
	defer rows.Close()
	out := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan component id: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// AverageCosts returns weighted average cost per product (all SKUs/warehouses).
func (s *Store) AverageCosts(ctx context.Context, tenantID int64, productIDs []int64) (map[int64]decimal.Decimal, error) {
	out := make(map[int64]decimal.Decimal, len(productIDs))
	if len(productIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, 0, len(productIDs))
	args := []any{tenantID}
	for _, id := range productIDs {
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT product_id,
		       COALESCE(SUM(quantity * avg_cost) / NULLIF(SUM(quantity), 0), 0)
		FROM inv_stock_balance
		WHERE tenant_id = ? AND product_id IN (`+strings.Join(placeholders, ",")+`)
		GROUP BY product_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("average costs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var productID int64
		var cost string
		if err := rows.Scan(&productID, &cost); err != nil {
			return nil, fmt.Errorf("scan average cost: %w", err)
		}
		value, err := dec.FromDB(cost)
		if err != nil {
			return nil, err
		}
		out[productID] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("average cost rows: %w", err)
	}
	return out, nil
}

/* ------------------------------------------------------------------ */
/* Shared helpers                                                     */
/* ------------------------------------------------------------------ */

// NextDocNo reserves and formats the next number for a doc type/period.
func (s *Store) NextDocNo(ctx context.Context, tx *sql.Tx, tenantID int64, docType, period, prefix string) (string, error) {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_doc_sequence (tenant_id, doc_type, period, next_no)
		VALUES (?, ?, ?, 1)
		ON DUPLICATE KEY UPDATE next_no = next_no + 1`,
		tenantID, docType, period); err != nil {
		return "", fmt.Errorf("advance doc sequence: %w", err)
	}
	var next int64
	if err := tx.QueryRowContext(ctx, `
		SELECT next_no FROM sys_doc_sequence
		WHERE tenant_id = ? AND doc_type = ? AND period = ?
		FOR UPDATE`, tenantID, docType, period).Scan(&next); err != nil {
		return "", fmt.Errorf("read doc sequence: %w", err)
	}
	return fmt.Sprintf("%s-%s-%05d", prefix, period, next), nil
}

var (
	errBOMStale          = fmt.Errorf("BOM was modified or is not a draft")
	errWorkOrderStale    = fmt.Errorf("work order was modified")
	errWorkOrderState    = fmt.Errorf("work order status does not allow this action")
	errBOMNotFound       = fmt.Errorf("BOM not found")
	errWorkOrderNotFound = fmt.Errorf("work order not found")
)

func nullTimePtr(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	t := value.Time
	return &t
}

func dateValue(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.Format("2006-01-02")
}

func marshalCustom(fields map[string]any) (any, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return string(raw), nil
}

func unmarshalCustom(raw sql.NullString) (map[string]any, error) {
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return nil, nil
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(raw.String), &fields); err != nil {
		return nil, err
	}
	return fields, nil
}
