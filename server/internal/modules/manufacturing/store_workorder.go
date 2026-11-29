package manufacturing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/modules/purchasing"
)

/* ------------------------------------------------------------------ */
/* Work order reads                                                   */
/* ------------------------------------------------------------------ */

// ListWorkOrders returns headers with product and partner names.
func (s *Store) ListWorkOrders(ctx context.Context, tenantID int64, f WorkOrderListFilter, warehouseIDs []string, restricted bool) ([]WorkOrder, error) {
	where := []string{"w.tenant_id = ?", "w.deleted_at IS NULL"}
	args := []any{tenantID}
	if restricted {
		if len(warehouseIDs) == 0 {
			where = append(where, "1 = 0")
		} else {
			placeholders := make([]string, 0, len(warehouseIDs))
			for _, id := range warehouseIDs {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
			where = append(where, `EXISTS (
				SELECT 1 FROM mfg_work_order_material m
				WHERE m.work_order_id = w.id AND m.warehouse_id IN (`+strings.Join(placeholders, ",")+`))`)
		}
	}
	if f.Status != "" {
		where = append(where, "w.status = ?")
		args = append(args, f.Status)
	}
	if f.ProductID > 0 {
		where = append(where, "w.product_id = ?")
		args = append(args, f.ProductID)
	}
	if f.SourceID > 0 {
		where = append(where, "w.source_doc_id = ?")
		args = append(args, f.SourceID)
	}
	if f.Q != "" {
		where = append(where, "(w.doc_no LIKE ? OR p.code LIKE ? OR p.name LIKE ?)")
		like := "%" + f.Q + "%"
		args = append(args, like, like, like)
	}
	if f.From != nil {
		where = append(where, "w.planned_start >= ?")
		args = append(args, f.From.Format("2006-01-02"))
	}
	if f.To != nil {
		where = append(where, "w.planned_start <= ?")
		args = append(args, f.To.Format("2006-01-02"))
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT w.id, w.tenant_id, w.doc_no, w.product_id, p.code, p.name, COALESCE(p.spec, ''),
		       COALESCE((SELECT id FROM md_product_sku s
		                 WHERE s.product_id = p.id AND s.tenant_id = p.tenant_id
		                   AND s.is_default = 1 AND s.deleted_at IS NULL
		                 ORDER BY s.id LIMIT 1), 0),
		       COALESCE(p.base_unit_id, 0), COALESCE(u.name, ''),
		       COALESCE(w.bom_id, 0), COALESCE(w.bom_version, ''),
		       COALESCE(w.source_doc_id, 0), COALESCE(w.source_doc_no, ''),
		       COALESCE(w.partner_id, 0), COALESCE(pa.name, ''),
		       w.planned_qty, w.completed_qty, w.status, w.planned_start, w.planned_end,
		       w.actual_start, w.actual_end, w.updated_at, w.version
		FROM mfg_work_order w
		JOIN md_product p ON p.id = w.product_id AND p.tenant_id = w.tenant_id
		LEFT JOIN md_unit u ON u.id = p.base_unit_id AND u.tenant_id = p.tenant_id
		LEFT JOIN md_partner pa ON pa.id = w.partner_id AND pa.tenant_id = w.tenant_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY w.created_at DESC, w.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list work orders: %w", err)
	}
	defer rows.Close()
	out := make([]WorkOrder, 0)
	for rows.Next() {
		var (
			w                        WorkOrder
			plannedQty, completedQty string
			plannedStart, plannedEnd sql.NullTime
			actualStart, actualEnd   sql.NullTime
		)
		if err := rows.Scan(&w.ID, &w.TenantID, &w.DocNo, &w.ProductID, &w.ProductCode,
			&w.ProductName, &w.Spec, &w.SKUID, &w.UnitID, &w.UnitName, &w.BOMID, &w.BOMVersion,
			&w.SourceDocID, &w.SourceDocNo, &w.PartnerID, &w.PartnerName,
			&plannedQty, &completedQty, &w.Status, &plannedStart, &plannedEnd,
			&actualStart, &actualEnd, &w.UpdatedAt, &w.Version); err != nil {
			return nil, fmt.Errorf("scan work order: %w", err)
		}
		if w.PlannedQty, err = dec.FromDB(plannedQty); err != nil {
			return nil, err
		}
		if w.CompletedQty, err = dec.FromDB(completedQty); err != nil {
			return nil, err
		}
		w.PlannedStart = nullTimePtr(plannedStart)
		w.PlannedEnd = nullTimePtr(plannedEnd)
		w.ActualStart = nullTimePtr(actualStart)
		w.ActualEnd = nullTimePtr(actualEnd)
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("work order rows: %w", err)
	}
	return out, nil
}

// GetWorkOrder loads a work order with materials and operations.
func (s *Store) GetWorkOrder(ctx context.Context, tenantID, id int64) (*WorkOrder, error) {
	w, err := s.loadWorkOrderHeader(ctx, s.db, tenantID, id, false)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, nil
	}
	if w.Materials, err = s.loadWorkOrderMaterials(ctx, s.db, tenantID, id, false); err != nil {
		return nil, err
	}
	if w.Operations, err = s.loadWorkOrderOperations(ctx, s.db, tenantID, id); err != nil {
		return nil, err
	}
	return w, nil
}

// LockWorkOrder locks the header row for a state transition.
func (s *Store) LockWorkOrder(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*WorkOrder, error) {
	return s.loadWorkOrderHeader(ctx, tx, tenantID, id, true)
}

func (s *Store) loadWorkOrderHeader(ctx context.Context, q queryer, tenantID, id int64, forUpdate bool) (*WorkOrder, error) {
	query := `
		SELECT w.id, w.tenant_id, w.doc_no, w.product_id, p.code, p.name, COALESCE(p.spec, ''),
		       COALESCE((SELECT id FROM md_product_sku s
		                 WHERE s.product_id = p.id AND s.tenant_id = p.tenant_id
		                   AND s.is_default = 1 AND s.deleted_at IS NULL
		                 ORDER BY s.id LIMIT 1), 0),
		       COALESCE(p.base_unit_id, 0), COALESCE(u.name, ''),
		       COALESCE(w.bom_id, 0), COALESCE(w.bom_version, ''),
		       COALESCE(w.source_doc_id, 0), COALESCE(w.source_doc_no, ''),
		       COALESCE(w.partner_id, 0), COALESCE(pa.name, ''),
		       w.planned_qty, w.completed_qty, w.cost_posted, w.status, w.planned_start, w.planned_end,
		       w.actual_start, w.actual_end, w.custom_fields, COALESCE(w.remark, ''),
		       COALESCE(w.issue_doc_id, 0), COALESCE(w.return_doc_id, 0),
		       COALESCE(w.receipt_doc_id, 0), w.created_by, w.created_at, w.updated_at, w.version
		FROM mfg_work_order w
		JOIN md_product p ON p.id = w.product_id AND p.tenant_id = w.tenant_id
		LEFT JOIN md_unit u ON u.id = p.base_unit_id AND u.tenant_id = p.tenant_id
		LEFT JOIN md_partner pa ON pa.id = w.partner_id AND pa.tenant_id = w.tenant_id
		WHERE w.tenant_id = ? AND w.id = ? AND w.deleted_at IS NULL`
	if forUpdate {
		query += " FOR UPDATE"
	}
	var (
		w                        WorkOrder
		plannedQty, completedQty string
		costPosted               string
		plannedStart, plannedEnd sql.NullTime
		actualStart, actualEnd   sql.NullTime
		customRaw                sql.NullString
	)
	err := q.QueryRowContext(ctx, query, tenantID, id).Scan(
		&w.ID, &w.TenantID, &w.DocNo, &w.ProductID, &w.ProductCode, &w.ProductName, &w.Spec,
		&w.SKUID, &w.UnitID, &w.UnitName, &w.BOMID, &w.BOMVersion, &w.SourceDocID, &w.SourceDocNo,
		&w.PartnerID, &w.PartnerName, &plannedQty, &completedQty, &costPosted, &w.Status,
		&plannedStart, &plannedEnd, &actualStart, &actualEnd, &customRaw, &w.Remark,
		&w.IssueDocID, &w.ReturnDocID, &w.ReceiptDocID, &w.CreatedBy, &w.CreatedAt,
		&w.UpdatedAt, &w.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get work order: %w", err)
	}
	if w.PlannedQty, err = dec.FromDB(plannedQty); err != nil {
		return nil, err
	}
	if w.CompletedQty, err = dec.FromDB(completedQty); err != nil {
		return nil, err
	}
	if w.CostPosted, err = dec.FromDB(costPosted); err != nil {
		return nil, err
	}
	w.PlannedStart = nullTimePtr(plannedStart)
	w.PlannedEnd = nullTimePtr(plannedEnd)
	w.ActualStart = nullTimePtr(actualStart)
	w.ActualEnd = nullTimePtr(actualEnd)
	if w.CustomFields, err = unmarshalCustom(customRaw); err != nil {
		return nil, err
	}
	return &w, nil
}

// LockMaterials locks and loads all material rows of a work order.
func (s *Store) LockWorkOrderMaterials(ctx context.Context, tx *sql.Tx, tenantID, id int64) ([]WorkOrderMaterial, error) {
	return s.loadWorkOrderMaterials(ctx, tx, tenantID, id, true)
}

func (s *Store) loadWorkOrderMaterials(ctx context.Context, q queryer, tenantID, id int64, forUpdate bool) ([]WorkOrderMaterial, error) {
	query := `
		SELECT m.id, m.tenant_id, m.work_order_id, COALESCE(m.bom_line_id, 0), m.line_no,
		       m.component_product_id, p.code, p.name, COALESCE(p.spec, ''), m.component_sku_id,
		       m.unit_id, u.name, m.required_qty, m.issued_qty, m.issued_amount,
		       m.warehouse_id, COALESCE(m.remark, '')
		FROM mfg_work_order_material m
		JOIN md_product p ON p.id = m.component_product_id AND p.tenant_id = m.tenant_id
		JOIN md_unit u ON u.id = m.unit_id AND u.tenant_id = m.tenant_id
		WHERE m.tenant_id = ? AND m.work_order_id = ?
		ORDER BY m.line_no, m.id`
	if forUpdate {
		query += " FOR UPDATE"
	}
	rows, err := q.QueryContext(ctx, query, tenantID, id)
	if err != nil {
		return nil, fmt.Errorf("load work order materials: %w", err)
	}
	defer rows.Close()
	out := make([]WorkOrderMaterial, 0)
	for rows.Next() {
		var (
			m                        WorkOrderMaterial
			required, issued, amount string
		)
		if err := rows.Scan(&m.ID, &m.TenantID, &m.WorkOrderID, &m.BOMLineID, &m.LineNo,
			&m.ProductID, &m.ProductCode, &m.ProductName, &m.Spec, &m.SKUID, &m.UnitID,
			&m.UnitName, &required, &issued, &amount, &m.WarehouseID, &m.Remark); err != nil {
			return nil, fmt.Errorf("scan work order material: %w", err)
		}
		if m.RequiredQty, err = dec.FromDB(required); err != nil {
			return nil, err
		}
		if m.IssuedQty, err = dec.FromDB(issued); err != nil {
			return nil, err
		}
		if m.IssuedAmount, err = dec.FromDB(amount); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("work order material rows: %w", err)
	}
	return out, nil
}

// LockWorkOrderOperation locks one operation and returns it.
func (s *Store) LockWorkOrderOperation(ctx context.Context, tx *sql.Tx, tenantID, workOrderID, opID int64) (*WorkOrderOperation, error) {
	ops, err := s.loadWorkOrderOperationsQuery(ctx, tx, tenantID, workOrderID, true)
	if err != nil {
		return nil, err
	}
	for i := range ops {
		if ops[i].ID == opID {
			return &ops[i], nil
		}
	}
	return nil, nil
}

func (s *Store) loadWorkOrderOperations(ctx context.Context, q queryer, tenantID, id int64) ([]WorkOrderOperation, error) {
	return s.loadWorkOrderOperationsQuery(ctx, q, tenantID, id, false)
}

func (s *Store) loadWorkOrderOperationsQuery(ctx context.Context, q queryer, tenantID, id int64, forUpdate bool) ([]WorkOrderOperation, error) {
	query := `
		SELECT id, tenant_id, work_order_id, seq_no, operation_type, name,
		       COALESCE(work_center, ''), status, COALESCE(operator_id, 0),
		       started_at, finished_at, good_qty, scrap_qty, setup_minutes, run_minutes,
		       cost_mode, cost_rate, setup_charged, cost, custom_fields, COALESCE(remark, '')
		FROM mfg_work_order_operation
		WHERE tenant_id = ? AND work_order_id = ?
		ORDER BY seq_no, id`
	if forUpdate {
		query += " FOR UPDATE"
	}
	rows, err := q.QueryContext(ctx, query, tenantID, id)
	if err != nil {
		return nil, fmt.Errorf("load work order operations: %w", err)
	}
	defer rows.Close()
	out := make([]WorkOrderOperation, 0)
	for rows.Next() {
		var (
			op                     WorkOrderOperation
			good, scrap            string
			setup, run, rate, cost string
			customRaw              sql.NullString
			started, finished      sql.NullTime
		)
		if err := rows.Scan(&op.ID, &op.TenantID, &op.WorkOrderID, &op.SeqNo, &op.OperationType,
			&op.Name, &op.WorkCenter, &op.Status, &op.OperatorID, &started, &finished,
			&good, &scrap, &setup, &run, &op.CostMode, &rate, &op.SetupCharged, &cost,
			&customRaw, &op.Remark); err != nil {
			return nil, fmt.Errorf("scan work order operation: %w", err)
		}
		if op.GoodQty, err = dec.FromDB(good); err != nil {
			return nil, err
		}
		if op.ScrapQty, err = dec.FromDB(scrap); err != nil {
			return nil, err
		}
		if op.SetupMinutes, err = dec.FromDB(setup); err != nil {
			return nil, err
		}
		if op.RunMinutes, err = dec.FromDB(run); err != nil {
			return nil, err
		}
		if op.CostRate, err = dec.FromDB(rate); err != nil {
			return nil, err
		}
		if op.Cost, err = dec.FromDB(cost); err != nil {
			return nil, err
		}
		op.StartedAt = nullTimePtr(started)
		op.FinishedAt = nullTimePtr(finished)
		if op.CustomFields, err = unmarshalCustom(customRaw); err != nil {
			return nil, err
		}
		out = append(out, op)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("work order operation rows: %w", err)
	}
	return out, nil
}

/* ------------------------------------------------------------------ */
/* Work order writes                                                  */
/* ------------------------------------------------------------------ */

// InsertWorkOrder inserts the header, material snapshot and operation snapshot.
func (s *Store) InsertWorkOrder(ctx context.Context, tx *sql.Tx, w *WorkOrder) error {
	w.ID = s.nextID()
	if w.Version == 0 {
		w.Version = 1
	}
	custom, err := marshalCustom(w.CustomFields)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO mfg_work_order
		    (id, tenant_id, doc_no, product_id, bom_id, bom_version, source_doc_id, source_doc_no,
		     partner_id, planned_qty, completed_qty, status, planned_start, planned_end,
		     custom_fields, remark, created_by, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?)`,
		w.ID, w.TenantID, w.DocNo, w.ProductID, nullableID(w.BOMID), nullString(w.BOMVersion),
		nullableID(w.SourceDocID), nullString(w.SourceDocNo), nullableID(w.PartnerID),
		dec.FormatQty(w.PlannedQty), w.Status, dateValue(w.PlannedStart), dateValue(w.PlannedEnd),
		custom, nullString(w.Remark), w.CreatedBy, w.Version); err != nil {
		return fmt.Errorf("insert work order: %w", err)
	}
	if err := s.replaceWorkOrderChildren(ctx, tx, w); err != nil {
		return err
	}
	return nil
}

// UpdateWorkOrderDraft replaces the header and requirement snapshot of a
// draft work order with optimistic locking.
func (s *Store) UpdateWorkOrderDraft(ctx context.Context, tx *sql.Tx, w *WorkOrder) error {
	custom, err := marshalCustom(w.CustomFields)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE mfg_work_order
		SET planned_qty = ?, planned_start = ?, planned_end = ?, custom_fields = ?, remark = ?,
		    bom_id = ?, bom_version = ?, version = version + 1
		WHERE tenant_id = ? AND id = ? AND status = 'DRAFT' AND version = ? AND deleted_at IS NULL`,
		dec.FormatQty(w.PlannedQty), dateValue(w.PlannedStart), dateValue(w.PlannedEnd),
		custom, nullString(w.Remark), nullableID(w.BOMID), nullString(w.BOMVersion),
		w.TenantID, w.ID, w.Version)
	if err != nil {
		return fmt.Errorf("update work order: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errWorkOrderStale
	}
	w.Version++
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM mfg_work_order_material WHERE tenant_id = ? AND work_order_id = ?`,
		w.TenantID, w.ID); err != nil {
		return fmt.Errorf("clear work order materials: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM mfg_work_order_operation WHERE tenant_id = ? AND work_order_id = ?`,
		w.TenantID, w.ID); err != nil {
		return fmt.Errorf("clear work order operations: %w", err)
	}
	return s.replaceWorkOrderChildren(ctx, tx, w)
}

func (s *Store) replaceWorkOrderChildren(ctx context.Context, tx *sql.Tx, w *WorkOrder) error {
	for i := range w.Materials {
		m := &w.Materials[i]
		m.ID = s.nextID()
		m.TenantID = w.TenantID
		m.WorkOrderID = w.ID
		if m.LineNo <= 0 {
			m.LineNo = i + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO mfg_work_order_material
			    (id, tenant_id, work_order_id, bom_line_id, line_no, component_product_id,
			     component_sku_id, unit_id, required_qty, issued_qty, issued_amount, warehouse_id, remark)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?)`,
			m.ID, m.TenantID, m.WorkOrderID, nullableID(m.BOMLineID), m.LineNo, m.ProductID,
			m.SKUID, m.UnitID, dec.FormatQty(m.RequiredQty), m.WarehouseID,
			nullString(m.Remark)); err != nil {
			return fmt.Errorf("insert work order material: %w", err)
		}
	}
	for i := range w.Operations {
		op := &w.Operations[i]
		op.ID = s.nextID()
		op.TenantID = w.TenantID
		op.WorkOrderID = w.ID
		if op.Status == "" {
			op.Status = OpStatusPending
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO mfg_work_order_operation
			    (id, tenant_id, work_order_id, seq_no, operation_type, name, work_center,
			     status, setup_minutes, run_minutes, cost_mode, cost_rate, setup_charged,
			     cost, custom_fields, remark)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?)`,
			op.ID, op.TenantID, op.WorkOrderID, op.SeqNo, op.OperationType, op.Name,
			nullString(op.WorkCenter), op.Status, dec.FormatQty(op.SetupMinutes),
			dec.FormatQty(op.RunMinutes), op.CostMode, dec.FormatCost(op.CostRate),
			nil, nullString(op.Remark)); err != nil {
			return fmt.Errorf("insert work order operation: %w", err)
		}
	}
	return nil
}

// DeleteDraftWorkOrder soft-deletes a DRAFT work order.
func (s *Store) DeleteDraftWorkOrder(ctx context.Context, tx *sql.Tx, tenantID, id int64, version int) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE mfg_work_order SET deleted_at = ?, version = version + 1
		WHERE tenant_id = ? AND id = ? AND status = 'DRAFT' AND version = ? AND deleted_at IS NULL`,
		s.now.Now(), tenantID, id, version)
	if err != nil {
		return fmt.Errorf("delete work order: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errWorkOrderStale
	}
	return nil
}

// TransitionWorkOrder applies a guarded status change.
func (s *Store) TransitionWorkOrder(ctx context.Context, tx *sql.Tx, tenantID, id int64, fromStatuses []string, toStatus string, setStarted, setEnded bool) error {
	placeholders := make([]string, 0, len(fromStatuses))
	args := []any{toStatus}
	if setStarted {
		args = append(args, s.now.Now())
	}
	if setEnded {
		args = append(args, s.now.Now())
	}
	args = append(args, tenantID, id)
	for _, status := range fromStatuses {
		placeholders = append(placeholders, "?")
		args = append(args, status)
	}
	set := []string{"status = ?", "version = version + 1"}
	if setStarted {
		set = append(set, "actual_start = COALESCE(actual_start, ?)")
	}
	if setEnded {
		set = append(set, "actual_end = ?")
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE mfg_work_order SET `+strings.Join(set, ", ")+`
		WHERE tenant_id = ? AND id = ? AND status IN (`+strings.Join(placeholders, ",")+`)
		  AND deleted_at IS NULL`, args...)
	if err != nil {
		return fmt.Errorf("transition work order: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errWorkOrderState
	}
	return nil
}

// UpdateMaterialIssue adjusts issued quantity/amount for a material row.
func (s *Store) UpdateMaterialIssue(ctx context.Context, tx *sql.Tx, tenantID, materialID int64, qtyDelta, amountDelta decimal.Decimal) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE mfg_work_order_material
		SET issued_qty = issued_qty + ?, issued_amount = issued_amount + ?
		WHERE tenant_id = ? AND id = ?`,
		dec.FormatQty(qtyDelta), dec.FormatAmount(amountDelta), tenantID, materialID)
	if err != nil {
		return fmt.Errorf("update material issue: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("material row not found")
	}
	return nil
}

// UpdateOperationReport persists one report and accumulated cost.
func (s *Store) UpdateOperationReport(ctx context.Context, tx *sql.Tx, op *WorkOrderOperation) error {
	custom, err := marshalCustom(op.CustomFields)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE mfg_work_order_operation
		SET status = ?, operator_id = ?, started_at = ?, finished_at = ?,
		    good_qty = ?, scrap_qty = ?, setup_charged = ?, cost = ?,
		    custom_fields = ?, remark = ?
		WHERE tenant_id = ? AND id = ?`,
		op.Status, nullableID(op.OperatorID), timeValue(op.StartedAt), timeValue(op.FinishedAt),
		dec.FormatQty(op.GoodQty), dec.FormatQty(op.ScrapQty), op.SetupCharged,
		dec.FormatAmount(op.Cost), custom, nullString(op.Remark), op.TenantID, op.ID); err != nil {
		return fmt.Errorf("update operation report: %w", err)
	}
	return nil
}

// IncrementCompleted posts a completion quantity, accumulates the cost posted
// to the receipt and updates status.
func (s *Store) IncrementCompleted(ctx context.Context, tx *sql.Tx, tenantID, id int64, quantity, postedCost decimal.Decimal, status string, ended bool) error {
	args := []any{dec.FormatQty(quantity), dec.FormatAmount(postedCost), status}
	set := []string{
		"completed_qty = completed_qty + ?", "cost_posted = cost_posted + ?",
		"status = ?", "version = version + 1",
	}
	if ended {
		set = append(set, "actual_end = ?")
		args = append(args, s.now.Now())
	}
	args = append(args, tenantID, id)
	if _, err := tx.ExecContext(ctx, `
		UPDATE mfg_work_order SET `+strings.Join(set, ", ")+`
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, args...); err != nil {
		return fmt.Errorf("update completed quantity: %w", err)
	}
	return nil
}

// SetWorkOrderDoc links the production document id for a movement type.
func (s *Store) SetWorkOrderDoc(ctx context.Context, tx *sql.Tx, tenantID, id int64, column string, docID int64) error {
	switch column {
	case "issue_doc_id", "return_doc_id", "receipt_doc_id":
	default:
		return fmt.Errorf("invalid work order document column %q", column)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE mfg_work_order SET `+column+` = ?, version = version + 1
		WHERE tenant_id = ? AND id = ?`, docID, tenantID, id); err != nil {
		return fmt.Errorf("link work order document: %w", err)
	}
	return nil
}

/* ------------------------------------------------------------------ */
/* Shortage                                                           */
/* ------------------------------------------------------------------ */

// OpenMaterialDemand aggregates remaining material demand by stock key.
type OpenMaterialDemand struct {
	ProductID   int64
	SKUID       int64
	WarehouseID int64
	RequiredQty decimal.Decimal
	IssuedQty   decimal.Decimal
	WorkOrders  int
}

// ListOpenDemand aggregates remaining requirements of RELEASED/IN_PROGRESS
// work orders.
func (s *Store) ListOpenDemand(ctx context.Context, tenantID int64) ([]OpenMaterialDemand, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.component_product_id, m.component_sku_id, m.warehouse_id,
		       SUM(m.required_qty), SUM(m.issued_qty), COUNT(DISTINCT m.work_order_id)
		FROM mfg_work_order_material m
		JOIN mfg_work_order w ON w.id = m.work_order_id AND w.tenant_id = m.tenant_id
		WHERE m.tenant_id = ? AND w.deleted_at IS NULL
		  AND w.status IN ('RELEASED', 'IN_PROGRESS')
		GROUP BY m.component_product_id, m.component_sku_id, m.warehouse_id
		ORDER BY m.component_product_id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list open material demand: %w", err)
	}
	defer rows.Close()
	out := make([]OpenMaterialDemand, 0)
	for rows.Next() {
		var (
			row              OpenMaterialDemand
			required, issued string
		)
		if err := rows.Scan(&row.ProductID, &row.SKUID, &row.WarehouseID,
			&required, &issued, &row.WorkOrders); err != nil {
			return nil, fmt.Errorf("scan material demand: %w", err)
		}
		if row.RequiredQty, err = dec.FromDB(required); err != nil {
			return nil, err
		}
		if row.IssuedQty, err = dec.FromDB(issued); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("material demand rows: %w", err)
	}
	return out, nil
}

// StockAvailability returns on-hand quantity per product/SKU/warehouse.
func (s *Store) StockAvailability(ctx context.Context, tenantID int64) (map[stockKey]decimal.Decimal, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT product_id, sku_id, warehouse_id, quantity
		FROM inv_stock_balance WHERE tenant_id = ?`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("stock availability: %w", err)
	}
	defer rows.Close()
	out := make(map[stockKey]decimal.Decimal)
	for rows.Next() {
		var (
			key stockKey
			qty string
		)
		if err := rows.Scan(&key.productID, &key.skuID, &key.warehouseID, &qty); err != nil {
			return nil, fmt.Errorf("scan stock availability: %w", err)
		}
		value, err := dec.FromDB(qty)
		if err != nil {
			return nil, err
		}
		out[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("stock availability rows: %w", err)
	}
	return out, nil
}

// ProductRefs resolves product display data for shortage rows.
func (s *Store) ProductRefs(ctx context.Context, tenantID int64, ids []int64) (map[int64]ProductRef, error) {
	out := make(map[int64]ProductRef, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := make([]string, 0, len(ids))
	args := []any{tenantID}
	for _, id := range ids {
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, code, name, COALESCE(spec, '')
		FROM md_product WHERE tenant_id = ? AND id IN (`+strings.Join(placeholders, ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("product refs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ref ProductRef
		if err := rows.Scan(&ref.ID, &ref.Code, &ref.Name, &ref.Spec); err != nil {
			return nil, fmt.Errorf("scan product ref: %w", err)
		}
		out[ref.ID] = ref
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("product ref rows: %w", err)
	}
	return out, nil
}

// WarehouseNames resolves warehouse display names.
func (s *Store) WarehouseNames(ctx context.Context, tenantID int64, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := make([]string, 0, len(ids))
	args := []any{tenantID}
	for _, id := range ids {
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name FROM md_warehouse
		WHERE tenant_id = ? AND id IN (`+strings.Join(placeholders, ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("warehouse names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan warehouse name: %w", err)
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("warehouse name rows: %w", err)
	}
	return out, nil
}

/* ------------------------------------------------------------------ */
/* Production documents                                               */
/* ------------------------------------------------------------------ */

// ProductionLine is one biz_document_line to insert.
type ProductionLine struct {
	ProductID   int64
	SKUID       int64
	UnitID      int64
	Quantity    decimal.Decimal
	UnitCost    decimal.Decimal
	WarehouseID int64
	BatchNo     string
	Remark      string
	DocLineID   int64
}

// ProductionDocument is the header for a production movement.
type ProductionDocument struct {
	ID          int64
	TenantID    int64
	DocNo       string
	DocType     string
	DocDate     time.Time
	WorkOrderID int64
	WorkOrderNo string
	WarehouseID int64
	PartnerID   int64
	TotalQty    decimal.Decimal
	TotalAmount decimal.Decimal
	Remark      string
	CreatedBy   int64
	Lines       []ProductionLine
}

// InsertProductionDocument writes biz_document + lines and assigns line ids.
func (s *Store) InsertProductionDocument(ctx context.Context, tx *sql.Tx, doc *ProductionDocument) error {
	doc.ID = s.nextID()
	// Issue documents record the operator as the outbound handler; returns and
	// receipts leave the optional people fields empty.
	var handlerID any
	if doc.DocType == DocTypeProductionIssue {
		handlerID = doc.CreatedBy
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO biz_document
		    (id, tenant_id, doc_type, doc_no, doc_date, partner_id, warehouse_id, status,
		     fulfillment_status, source_doc_id, source_doc_no, total_qty, total_amount,
		     remark, created_by, approved_by, approved_at, handler_id, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'APPROVED', 'NONE', ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		doc.ID, doc.TenantID, doc.DocType, doc.DocNo, doc.DocDate.Format("2006-01-02"),
		nullableID(doc.PartnerID), nullableID(doc.WarehouseID), nullableID(doc.WorkOrderID),
		nullString(doc.WorkOrderNo), dec.FormatQty(doc.TotalQty),
		dec.FormatAmount(doc.TotalAmount), nullString(doc.Remark), doc.CreatedBy,
		nullableID(doc.CreatedBy), s.now.Now(), handlerID); err != nil {
		return fmt.Errorf("insert production document: %w", err)
	}
	for i := range doc.Lines {
		line := &doc.Lines[i]
		line.DocLineID = s.nextID()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO biz_document_line
			    (id, tenant_id, document_id, line_no, product_id, sku_id, unit_id,
			     quantity, base_quantity, unit_price, amount, warehouse_id, batch_no, remark)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			line.DocLineID, doc.TenantID, doc.ID, i+1, line.ProductID, line.SKUID, line.UnitID,
			dec.FormatQty(line.Quantity), dec.FormatQty(line.Quantity),
			dec.FormatCost(line.UnitCost), dec.FormatAmount(line.Quantity.Mul(line.UnitCost)),
			line.WarehouseID, nullString(line.BatchNo), nullString(line.Remark)); err != nil {
			return fmt.Errorf("insert production document line: %w", err)
		}
	}
	return nil
}

// WarehouseExists reports whether an enabled warehouse belongs to the tenant.
func (s *Store) WarehouseExists(ctx context.Context, tenantID, id int64) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM md_warehouse
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id).Scan(&count); err != nil {
		return false, fmt.Errorf("check warehouse: %w", err)
	}
	return count > 0, nil
}

// LedgerCost is the effective cost of one posted ledger line.
type LedgerCost struct {
	UnitCost decimal.Decimal
	Amount   decimal.Decimal
}

// LedgerCostsByLine returns posted costs keyed by biz_document_line id.
func (s *Store) LedgerCostsByLine(ctx context.Context, tx *sql.Tx, tenantID, postingID int64) (map[int64]LedgerCost, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT document_line_id, unit_cost, amount
		FROM inv_stock_ledger
		WHERE tenant_id = ? AND posting_id = ?`, tenantID, postingID)
	if err != nil {
		return nil, fmt.Errorf("load ledger costs: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]LedgerCost)
	for rows.Next() {
		var (
			lineID        int64
			unitCost, amt string
		)
		if err := rows.Scan(&lineID, &unitCost, &amt); err != nil {
			return nil, fmt.Errorf("scan ledger cost: %w", err)
		}
		cost, err := dec.FromDB(unitCost)
		if err != nil {
			return nil, err
		}
		amount, err := dec.FromDB(amt)
		if err != nil {
			return nil, err
		}
		out[lineID] = LedgerCost{UnitCost: cost, Amount: amount}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ledger cost rows: %w", err)
	}
	return out, nil
}

// ProductionDocumentRef is a short reference to a production document.
type ProductionDocumentRef struct {
	ID        int64
	DocType   string
	DocNo     string
	DocDate   string
	TotalQty  decimal.Decimal
	CreatedAt time.Time
}

// ListProductionDocuments lists issue/return/receipt documents of a work order.
func (s *Store) ListProductionDocuments(ctx context.Context, tenantID, workOrderID int64) ([]ProductionDocumentRef, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, doc_type, doc_no, doc_date, total_qty, created_at
		FROM biz_document
		WHERE tenant_id = ? AND source_doc_id = ?
		  AND doc_type IN ('PRODUCTION_ISSUE', 'PRODUCTION_RETURN', 'PRODUCTION_RECEIPT')
		  AND deleted_at IS NULL
		ORDER BY created_at, id`, tenantID, workOrderID)
	if err != nil {
		return nil, fmt.Errorf("list production documents: %w", err)
	}
	defer rows.Close()
	out := make([]ProductionDocumentRef, 0)
	for rows.Next() {
		var (
			ref      ProductionDocumentRef
			docDate  time.Time
			totalQty string
		)
		if err := rows.Scan(&ref.ID, &ref.DocType, &ref.DocNo, &docDate, &totalQty, &ref.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan production document: %w", err)
		}
		ref.DocDate = docDate.Format("2006-01-02")
		if ref.TotalQty, err = dec.FromDB(totalQty); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("production document rows: %w", err)
	}
	return out, nil
}

/* ------------------------------------------------------------------ */
/* Internal types                                                     */
/* ------------------------------------------------------------------ */

type stockKey struct {
	productID   int64
	skuID       int64
	warehouseID int64
}

// ProductRef is the subset of product display data used by reports.
type ProductRef struct {
	ID   int64
	Code string
	Name string
	Spec string
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func timeValue(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UTC()
}

// ProductionDocHeader is the joined header data for printing a production
// document (PRODUCTION_ISSUE/RETURN/RECEIPT).
type ProductionDocHeader struct {
	ID             int64
	DocType        string
	DocNo          string
	DocDate        time.Time
	Status         string
	WarehouseID    int64
	WarehouseName  string
	PartnerID      int64
	PartnerName    string
	SourceDocNo    string
	TotalQty       decimal.Decimal
	TotalAmount    decimal.Decimal
	Remark         string
	CreatedBy      int64
	CreatedByName  string
	ApprovedBy     *int64
	ApprovedByName string
	Salesperson    *purchasing.PersonRef
	Handler        *purchasing.PersonRef
}

// ProductionDocLine is one joined production document line.
type ProductionDocLine struct {
	ID          int64
	LineNo      int
	ProductID   int64
	ProductCode string
	ProductName string
	Spec        string
	SKUID       int64
	UnitID      int64
	UnitName    string
	Quantity    decimal.Decimal
	UnitPrice   decimal.Decimal
	Amount      decimal.Decimal
	WarehouseID int64
	BatchNo     string
	Remark      string
}

// GetProductionDocument loads one production document with display fields.
func (s *Store) GetProductionDocument(ctx context.Context, tenantID, id int64) (*ProductionDocHeader, []ProductionDocLine, error) {
	var (
		header                ProductionDocHeader
		docDate               time.Time
		warehouseID           sql.NullInt64
		partnerID             sql.NullInt64
		warehouseName         sql.NullString
		partnerName           sql.NullString
		sourceDocNo           sql.NullString
		totalQty, totalAmount string
		remark                sql.NullString
		createdByName         sql.NullString
		approvedBy            sql.NullInt64
		approvedByName        sql.NullString
		salespersonID         sql.NullInt64
		salespersonName       sql.NullString
		handlerID             sql.NullInt64
		handlerName           sql.NullString
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT d.id, d.doc_type, d.doc_no, d.doc_date, d.status,
		       d.warehouse_id, w.name, d.partner_id, p.name, d.source_doc_no,
		       d.total_qty, d.total_amount, d.remark,
		       d.created_by, COALESCE(cu.display_name, ''),
		       d.approved_by, COALESCE(au.display_name, ''),
		       d.salesperson_id, COALESCE(su.display_name, ''),
		       d.handler_id, COALESCE(hu.display_name, '')
		FROM biz_document d
		LEFT JOIN md_warehouse w ON w.id = d.warehouse_id AND w.tenant_id = d.tenant_id
		LEFT JOIN md_partner p ON p.id = d.partner_id AND p.tenant_id = d.tenant_id
		LEFT JOIN sys_user cu ON cu.tenant_id = d.tenant_id AND cu.id = d.created_by
		LEFT JOIN sys_user au ON au.tenant_id = d.tenant_id AND au.id = d.approved_by
		LEFT JOIN sys_user su ON su.tenant_id = d.tenant_id AND su.id = d.salesperson_id
		LEFT JOIN sys_user hu ON hu.tenant_id = d.tenant_id AND hu.id = d.handler_id
		WHERE d.tenant_id = ? AND d.id = ? AND d.deleted_at IS NULL`,
		tenantID, id).Scan(&header.ID, &header.DocType, &header.DocNo, &docDate, &header.Status,
		&warehouseID, &warehouseName, &partnerID, &partnerName, &sourceDocNo,
		&totalQty, &totalAmount, &remark,
		&header.CreatedBy, &createdByName,
		&approvedBy, &approvedByName,
		&salespersonID, &salespersonName,
		&handlerID, &handlerName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get production document: %w", err)
	}
	header.DocDate = docDate
	header.WarehouseID = warehouseID.Int64
	header.WarehouseName = warehouseName.String
	header.PartnerID = partnerID.Int64
	header.PartnerName = partnerName.String
	header.SourceDocNo = sourceDocNo.String
	header.Remark = remark.String
	header.CreatedByName = createdByName.String
	if approvedBy.Valid {
		v := approvedBy.Int64
		header.ApprovedBy = &v
	}
	header.ApprovedByName = approvedByName.String
	header.Salesperson = personRef(salespersonID, salespersonName)
	header.Handler = personRef(handlerID, handlerName)
	if header.TotalQty, err = dec.FromDB(totalQty); err != nil {
		return nil, nil, err
	}
	if header.TotalAmount, err = dec.FromDB(totalAmount); err != nil {
		return nil, nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.line_no, l.product_id, mp.code, mp.name, COALESCE(mp.spec, ''),
		       l.sku_id, l.unit_id, mu.name, l.quantity, l.unit_price, l.amount,
		       l.warehouse_id, COALESCE(l.batch_no, ''), COALESCE(l.remark, '')
		FROM biz_document_line l
		JOIN md_product mp ON mp.id = l.product_id AND mp.tenant_id = l.tenant_id
		JOIN md_unit mu ON mu.id = l.unit_id AND mu.tenant_id = l.tenant_id
		WHERE l.tenant_id = ? AND l.document_id = ?
		ORDER BY l.line_no, l.id`, tenantID, id)
	if err != nil {
		return nil, nil, fmt.Errorf("load production document lines: %w", err)
	}
	defer rows.Close()
	lines := make([]ProductionDocLine, 0)
	for rows.Next() {
		var (
			line                       ProductionDocLine
			quantity, price, amountRaw string
		)
		if err := rows.Scan(&line.ID, &line.LineNo, &line.ProductID, &line.ProductCode,
			&line.ProductName, &line.Spec, &line.SKUID, &line.UnitID, &line.UnitName,
			&quantity, &price, &amountRaw, &line.WarehouseID, &line.BatchNo, &line.Remark); err != nil {
			return nil, nil, fmt.Errorf("scan production document line: %w", err)
		}
		if line.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, nil, err
		}
		if line.UnitPrice, err = dec.FromDB(price); err != nil {
			return nil, nil, err
		}
		if line.Amount, err = dec.FromDB(amountRaw); err != nil {
			return nil, nil, err
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("production document line rows: %w", err)
	}
	return &header, lines, nil
}

// ProductionDocFilter is the document-center filter for production documents.
type ProductionDocFilter struct {
	DocType     string
	Status      string
	WarehouseID int64
	From        *time.Time
	To          *time.Time
	Q           string
}

// ProductionDocSummaryRow is one production document list row.
type ProductionDocSummaryRow struct {
	ID             int64
	DocType        string
	DocNo          string
	DocDate        time.Time
	Status         string
	WarehouseID    int64
	WarehouseName  string
	PartnerID      int64
	PartnerName    string
	TotalQty       decimal.Decimal
	TotalAmount    decimal.Decimal
	SourceDocNo    string
	Remark         string
	CreatedBy      int64
	CreatedByName  string
	ApprovedByName string
	Salesperson    *purchasing.PersonRef
	Handler        *purchasing.PersonRef
	UpdatedAt      time.Time
}

// ListProductionDocumentPage lists production documents with warehouse scope.
func (s *Store) ListProductionDocumentPage(ctx context.Context, tenantID int64, f ProductionDocFilter, warehouseIDs []string, restricted bool, limit, offset int) ([]ProductionDocSummaryRow, int64, error) {
	where := []string{"d.tenant_id = ?", "d.deleted_at IS NULL",
		"d.doc_type IN ('PRODUCTION_ISSUE', 'PRODUCTION_RETURN', 'PRODUCTION_RECEIPT')"}
	args := []any{tenantID}
	if f.DocType != "" {
		where = append(where, "d.doc_type = ?")
		args = append(args, f.DocType)
	}
	if f.Status != "" {
		where = append(where, "d.status = ?")
		args = append(args, f.Status)
	}
	if f.WarehouseID > 0 {
		where = append(where, "d.warehouse_id = ?")
		args = append(args, f.WarehouseID)
	}
	if restricted {
		if len(warehouseIDs) == 0 {
			where = append(where, "1 = 0")
		} else {
			placeholders := make([]string, 0, len(warehouseIDs))
			for _, id := range warehouseIDs {
				placeholders = append(placeholders, "?")
				args = append(args, id)
			}
			where = append(where, "d.warehouse_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if f.From != nil {
		where = append(where, "d.doc_date >= ?")
		args = append(args, f.From.Format("2006-01-02"))
	}
	if f.To != nil {
		where = append(where, "d.doc_date <= ?")
		args = append(args, f.To.Format("2006-01-02"))
	}
	if f.Q != "" {
		where = append(where, "(d.doc_no LIKE ? OR COALESCE(d.source_doc_no, '') LIKE ? OR COALESCE(d.remark, '') LIKE ?)")
		like := "%" + f.Q + "%"
		args = append(args, like, like, like)
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM biz_document d WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count production documents: %w", err)
	}
	if total == 0 {
		return []ProductionDocSummaryRow{}, 0, nil
	}
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.doc_type, d.doc_no, d.doc_date, d.status,
		       COALESCE(d.warehouse_id, 0), COALESCE(w.name, ''),
		       COALESCE(d.partner_id, 0), COALESCE(p.name, ''),
		       d.total_qty, d.total_amount, COALESCE(d.source_doc_no, ''),
		       COALESCE(d.remark, ''), d.created_by, COALESCE(u.display_name, ''),
		       COALESCE(au.display_name, ''),
		       d.salesperson_id, COALESCE(su.display_name, ''),
		       d.handler_id, COALESCE(hu.display_name, ''),
		       d.updated_at
		FROM biz_document d
		LEFT JOIN md_warehouse w ON w.id = d.warehouse_id AND w.tenant_id = d.tenant_id
		LEFT JOIN md_partner p ON p.id = d.partner_id AND p.tenant_id = d.tenant_id
		LEFT JOIN sys_user u ON u.id = d.created_by AND u.tenant_id = d.tenant_id
		LEFT JOIN sys_user au ON au.id = d.approved_by AND au.tenant_id = d.tenant_id
		LEFT JOIN sys_user su ON su.id = d.salesperson_id AND su.tenant_id = d.tenant_id
		LEFT JOIN sys_user hu ON hu.id = d.handler_id AND hu.tenant_id = d.tenant_id
		WHERE `+whereSQL+`
		ORDER BY d.doc_date DESC, d.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list production documents: %w", err)
	}
	defer rows.Close()
	out := make([]ProductionDocSummaryRow, 0)
	for rows.Next() {
		var (
			row                   ProductionDocSummaryRow
			totalQty, totalAmount string
			salespersonID         sql.NullInt64
			salespersonName       sql.NullString
			handlerID             sql.NullInt64
			handlerName           sql.NullString
		)
		if err := rows.Scan(&row.ID, &row.DocType, &row.DocNo, &row.DocDate, &row.Status,
			&row.WarehouseID, &row.WarehouseName, &row.PartnerID, &row.PartnerName,
			&totalQty, &totalAmount, &row.SourceDocNo, &row.Remark, &row.CreatedBy,
			&row.CreatedByName, &row.ApprovedByName,
			&salespersonID, &salespersonName, &handlerID, &handlerName,
			&row.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan production document: %w", err)
		}
		row.Salesperson = personRef(salespersonID, salespersonName)
		row.Handler = personRef(handlerID, handlerName)
		if row.TotalQty, err = dec.FromDB(totalQty); err != nil {
			return nil, 0, err
		}
		if row.TotalAmount, err = dec.FromDB(totalAmount); err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("production document rows: %w", err)
	}
	return out, total, nil
}

// personRef builds a display reference from nullable user columns.
func personRef(id sql.NullInt64, name sql.NullString) *purchasing.PersonRef {
	if !id.Valid || id.Int64 == 0 {
		return nil
	}
	return &purchasing.PersonRef{ID: idString(id.Int64), Name: name.String}
}
