package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

// ErrNotFound is returned when a document is missing or out of scope.
var ErrNotFound = errors.New("purchasing: not found")

// ErrVersionConflict is returned when the optimistic-lock version is stale.
var ErrVersionConflict = errors.New("purchasing: version conflict")

// Store persists documents and their lines.
type Store struct {
	db  *sql.DB
	ids *idgen.Generator
	now clock.Clock
}

// NewStore builds a store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now}
}

const documentSelect = `
	SELECT d.id, d.tenant_id, d.doc_type, d.doc_no, d.doc_date,
	       d.partner_id, COALESCE(p.name, ''),
	       d.warehouse_id, COALESCE(w.name, ''),
	       d.status, d.total_qty, d.total_amount, d.discount_amount, d.tax_amount,
	       d.remark, d.created_by, d.approved_by, d.approved_at, d.version, d.updated_at
	FROM biz_document d
	LEFT JOIN md_partner p ON p.tenant_id = d.tenant_id AND p.id = d.partner_id
	LEFT JOIN md_warehouse w ON w.tenant_id = d.tenant_id AND w.id = d.warehouse_id`

// NextID returns a new application id.
func (s *Store) NextID() int64 { return s.ids.Next() }

// ListDocuments returns a page of document headers.
func (s *Store) ListDocuments(ctx context.Context, tenantID int64, warehouseIDs []string, wRestricted bool, partnerIDs []string, pRestricted bool, f ListFilter, page httpx.Pagination) ([]Document, int64, error) {
	where := []string{"d.tenant_id = ?", "d.deleted_at IS NULL"}
	args := []any{tenantID}
	appendIn(&where, &args, "d.warehouse_id", warehouseIDs, wRestricted)
	appendIn(&where, &args, "d.partner_id", partnerIDs, pRestricted)
	if f.DocType != "" {
		where = append(where, "d.doc_type = ?")
		args = append(args, f.DocType)
	}
	if f.Status != "" {
		where = append(where, "d.status = ?")
		args = append(args, f.Status)
	}
	if f.PartnerID != 0 {
		where = append(where, "d.partner_id = ?")
		args = append(args, f.PartnerID)
	}
	if f.WarehouseID != 0 {
		where = append(where, "d.warehouse_id = ?")
		args = append(args, f.WarehouseID)
	}
	if f.From != nil {
		where = append(where, "d.doc_date >= ?")
		args = append(args, *f.From)
	}
	if f.To != nil {
		where = append(where, "d.doc_date <= ?")
		args = append(args, *f.To)
	}
	if f.Q != "" {
		like := "%" + strings.TrimSpace(f.Q) + "%"
		where = append(where, "(d.doc_no LIKE ? OR p.name LIKE ? OR d.remark LIKE ?)")
		args = append(args, like, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM biz_document d
		LEFT JOIN md_partner p ON p.tenant_id = d.tenant_id AND p.id = d.partner_id`+whereSQL,
		args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count documents: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, documentSelect+whereSQL+`
		ORDER BY d.doc_date DESC, d.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()
	out := make([]Document, 0, page.PageSize)
	for rows.Next() {
		doc, err := scanDocument(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, doc)
	}
	return out, total, rows.Err()
}

// GetDocument loads one document header.
func (s *Store) GetDocument(ctx context.Context, q queryer, tenantID, id int64, lock bool) (*Document, error) {
	query := documentSelect + `
		WHERE d.tenant_id = ? AND d.id = ? AND d.deleted_at IS NULL`
	if lock {
		query += " FOR UPDATE"
	}
	doc, err := scanDocument(q.QueryRowContext(ctx, query, tenantID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

// LoadLines returns the document lines in line order.
func (s *Store) LoadLines(ctx context.Context, q queryer, tenantID, documentID int64) ([]Line, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT l.id, l.line_no, l.product_id, p.code, p.name, p.spec,
		       l.sku_id, l.unit_id, u.name, l.quantity, l.base_quantity,
		       l.unit_price, l.amount, l.batch_no, l.remark
		FROM biz_document_line l
		JOIN md_product p ON p.tenant_id = l.tenant_id AND p.id = l.product_id
		JOIN md_unit u ON u.tenant_id = l.tenant_id AND u.id = l.unit_id
		WHERE l.tenant_id = ? AND l.document_id = ?
		ORDER BY l.line_no`, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("load document lines: %w", err)
	}
	defer rows.Close()
	out := make([]Line, 0)
	for rows.Next() {
		var (
			line      Line
			spec      sql.NullString
			skuID     sql.NullInt64
			quantity  string
			baseQty   string
			unitPrice string
			amount    string
			batchNo   sql.NullString
			remark    sql.NullString
		)
		if err := rows.Scan(&line.ID, &line.LineNo, &line.ProductID, &line.ProductCode,
			&line.ProductName, &spec, &skuID, &line.UnitID, &line.UnitName,
			&quantity, &baseQty, &unitPrice, &amount, &batchNo, &remark); err != nil {
			return nil, fmt.Errorf("scan document line: %w", err)
		}
		line.Spec = spec.String
		if skuID.Valid {
			line.SKUID = skuID.Int64
		}
		line.BatchNo = batchNo.String
		line.Remark = remark.String
		var err error
		if line.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if line.BaseQuantity, err = dec.FromDB(baseQty); err != nil {
			return nil, err
		}
		if line.UnitPrice, err = dec.FromDB(unitPrice); err != nil {
			return nil, err
		}
		if line.Amount, err = dec.FromDB(amount); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

// NextDocNo reserves and formats the next document number in the current tx.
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

// InsertDocument inserts a draft header.
func (s *Store) InsertDocument(ctx context.Context, tx *sql.Tx, doc *Document) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO biz_document
		    (id, tenant_id, doc_type, doc_no, doc_date, partner_id, warehouse_id,
		     status, total_qty, total_amount, discount_amount, tax_amount,
		     remark, created_by, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		doc.ID, doc.TenantID, doc.DocType, doc.DocNo, doc.DocDate, doc.PartnerID,
		doc.WarehouseID, doc.Status, dec.FormatQty(doc.TotalQty),
		dec.FormatAmount(doc.TotalAmount), dec.FormatAmount(doc.Discount),
		dec.FormatAmount(doc.Tax), nullString(doc.Remark), doc.CreatedBy, doc.Version)
	if err != nil {
		return fmt.Errorf("insert document: %w", err)
	}
	return nil
}

// InsertLines inserts all document lines.
func (s *Store) InsertLines(ctx context.Context, tx *sql.Tx, tenantID, documentID, warehouseID int64, lines []Line) error {
	for i := range lines {
		line := &lines[i]
		if line.ID == 0 {
			line.ID = s.ids.Next()
		}
		if line.LineNo == 0 {
			line.LineNo = i + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO biz_document_line
			    (id, tenant_id, document_id, line_no, product_id, sku_id, unit_id,
			     quantity, base_quantity, unit_price, tax_rate, amount, warehouse_id,
			     batch_no, remark)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?)`,
			line.ID, tenantID, documentID, line.LineNo, line.ProductID,
			nullableID(line.SKUID), line.UnitID, dec.FormatQty(line.Quantity),
			dec.FormatQty(line.BaseQuantity), dec.FormatCost(line.UnitPrice),
			dec.FormatAmount(line.Amount), warehouseID, nullString(line.BatchNo),
			nullString(line.Remark)); err != nil {
			return fmt.Errorf("insert document line: %w", err)
		}
	}
	return nil
}

// DeleteLines removes all lines of a draft.
func (s *Store) DeleteLines(ctx context.Context, tx *sql.Tx, tenantID, documentID int64) error {
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM biz_document_line WHERE tenant_id = ? AND document_id = ?`,
		tenantID, documentID); err != nil {
		return fmt.Errorf("delete document lines: %w", err)
	}
	return nil
}

// UpdateContent updates a draft with the optimistic version guard.
func (s *Store) UpdateContent(ctx context.Context, tx *sql.Tx, doc *Document, expectedVersion int) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_document
		SET doc_date = ?, partner_id = ?, warehouse_id = ?, remark = ?,
		    total_qty = ?, total_amount = ?, discount_amount = ?, tax_amount = ?,
		    version = version + 1
		WHERE tenant_id = ? AND id = ? AND version = ? AND status = 'DRAFT'`,
		doc.DocDate, doc.PartnerID, doc.WarehouseID, nullString(doc.Remark),
		dec.FormatQty(doc.TotalQty), dec.FormatAmount(doc.TotalAmount),
		dec.FormatAmount(doc.Discount), dec.FormatAmount(doc.Tax),
		doc.TenantID, doc.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update document: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVersionConflict
	}
	return nil
}

// UpdateStatus applies a state change and bumps the version.
func (s *Store) UpdateStatus(ctx context.Context, tx *sql.Tx, tenantID, id int64, status string, approvedBy *int64, approvedAt *time.Time) error {
	var approvedByArg any
	var approvedAtArg any
	if approvedBy != nil {
		approvedByArg = *approvedBy
	}
	if approvedAt != nil {
		approvedAtArg = *approvedAt
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_document
		SET status = ?, approved_by = ?, approved_at = ?, version = version + 1
		WHERE tenant_id = ? AND id = ?`,
		status, approvedByArg, approvedAtArg, tenantID, id)
	if err != nil {
		return fmt.Errorf("update document status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func scanDocument(row interface{ Scan(dest ...any) error }) (Document, error) {
	var (
		doc        Document
		partnerID  sql.NullInt64
		partner    sql.NullString
		warehouse  sql.NullInt64
		warehouseN sql.NullString
		totalQty   string
		totalAmt   string
		discount   string
		tax        string
		remark     sql.NullString
		approvedBy sql.NullInt64
		approvedAt sql.NullTime
	)
	if err := row.Scan(&doc.ID, &doc.TenantID, &doc.DocType, &doc.DocNo, &doc.DocDate,
		&partnerID, &partner, &warehouse, &warehouseN, &doc.Status,
		&totalQty, &totalAmt, &discount, &tax, &remark, &doc.CreatedBy,
		&approvedBy, &approvedAt, &doc.Version, &doc.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Document{}, sql.ErrNoRows
		}
		return Document{}, fmt.Errorf("scan document: %w", err)
	}
	if partnerID.Valid {
		doc.PartnerID = partnerID.Int64
	}
	doc.PartnerName = partner.String
	if warehouse.Valid {
		doc.WarehouseID = warehouse.Int64
	}
	doc.WarehouseName = warehouseN.String
	doc.Remark = remark.String
	var err error
	if doc.TotalQty, err = dec.FromDB(totalQty); err != nil {
		return Document{}, err
	}
	if doc.TotalAmount, err = dec.FromDB(totalAmt); err != nil {
		return Document{}, err
	}
	if doc.Discount, err = dec.FromDB(discount); err != nil {
		return Document{}, err
	}
	if doc.Tax, err = dec.FromDB(tax); err != nil {
		return Document{}, err
	}
	if approvedBy.Valid {
		v := approvedBy.Int64
		doc.ApprovedBy = &v
	}
	if approvedAt.Valid {
		t := approvedAt.Time.UTC()
		doc.ApprovedAt = &t
	}
	return doc, nil
}

func appendIn(where *[]string, args *[]any, col string, ids []string, restricted bool) {
	if !restricted {
		return
	}
	if len(ids) == 0 {
		*where = append(*where, "1 = 0")
		return
	}
	placeholders := make([]string, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		*args = append(*args, id)
	}
	*where = append(*where, col+" IN ("+strings.Join(placeholders, ",")+")")
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullString(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}
