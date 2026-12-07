package purchasing

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"stockforge/server/internal/core/dec"
)

// courierFeeDocType is the synthetic AP bill created for a delivery's shipping
// fee. It lives in biz_document so AR/AP, aging and payments treat the courier
// as an ordinary supplier; it carries no lines and no stock effect.
const courierFeeDocType = "COURIER_FEE"

// courierFeeDefaultName is the supplier created when a delivery carries a fee
// but no courier company name.
const courierFeeDefaultName = "快递公司"

// createCourierFeeBill records the sales delivery shipping fee as a payable to
// the courier company. It is a no-op when the delivery has no positive fee.
func (s *Service) createCourierFeeBill(ctx context.Context, tx *sql.Tx, doc *Document, actorID int64) error {
	fee := dec.Round(doc.ShippingFee, dec.ScaleAmount)
	if !fee.IsPositive() {
		return nil
	}
	name := strings.TrimSpace(doc.LogisticsCompany)
	if name == "" {
		name = courierFeeDefaultName
	}
	partnerID, err := s.ensureCourierSupplier(ctx, tx, doc.TenantID, name)
	if err != nil {
		return err
	}
	docNo, err := s.store.NextDocNo(ctx, tx, doc.TenantID, courierFeeDocType,
		doc.DocDate.Format("200601"), "KD")
	if err != nil {
		return internal(err)
	}
	feeID := s.store.ids.Next()
	now := s.now.Now()
	remark := "销售出库运费 · " + doc.DocNo
	if strings.TrimSpace(doc.LogisticsNo) != "" {
		remark += " · " + strings.TrimSpace(doc.LogisticsNo)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO biz_document
		    (id, tenant_id, doc_type, doc_no, doc_date, partner_id, status,
		     fulfillment_status, source_doc_id, source_doc_no,
		     total_qty, total_amount, discount_amount, tax_amount, paid_amount, debt_amount,
		     remark, created_by, approved_by, approved_at, version)
		VALUES (?, ?, ?, ?, ?, ?, 'APPROVED', 'NONE', ?, ?, 0, ?, 0, 0, 0, ?, ?, ?, ?, ?, 0)`,
		feeID, doc.TenantID, courierFeeDocType, docNo, doc.DocDate, partnerID,
		doc.ID, doc.DocNo,
		dec.FormatAmount(fee), dec.FormatAmount(fee), remark,
		actorID, actorID, now); err != nil {
		return fmt.Errorf("insert courier fee bill: %w", err)
	}
	return nil
}

// ensureCourierSupplier resolves the courier company to a supplier partner,
// creating it on first use. An existing customer-only partner is widened to
// BOTH so the courier can also be paid.
func (s *Service) ensureCourierSupplier(ctx context.Context, tx *sql.Tx, tenantID int64, name string) (int64, error) {
	var partnerID int64
	var partnerType string
	err := tx.QueryRowContext(ctx, `
		SELECT id, partner_type FROM md_partner
		WHERE tenant_id = ? AND name = ? AND deleted_at IS NULL
		ORDER BY id LIMIT 1`, tenantID, name).Scan(&partnerID, &partnerType)
	switch {
	case err == nil:
		if partnerType == "CUSTOMER" {
			if _, err := tx.ExecContext(ctx, `
				UPDATE md_partner SET partner_type = 'BOTH'
				WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
				tenantID, partnerID); err != nil {
				return 0, fmt.Errorf("widen courier partner type: %w", err)
			}
		}
		return partnerID, nil
	case !isNoRows(err):
		return 0, fmt.Errorf("find courier partner: %w", err)
	}

	newID := s.store.ids.Next()
	code := fmt.Sprintf("KD%d", newID)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_partner (id, tenant_id, code, name, partner_type)
		VALUES (?, ?, ?, ?, 'SUPPLIER')`, newID, tenantID, code, name); err != nil {
		return 0, fmt.Errorf("insert courier partner: %w", err)
	}
	return newID, nil
}

// removeCourierFeeBill voids the synthetic payable when its source delivery is
// unapproved or voided. A paid fee blocks the reversal so finance state stays
// consistent.
func (s *Service) removeCourierFeeBill(ctx context.Context, tx *sql.Tx, doc *Document) error {
	var (
		feeID   int64
		feeNo   string
		debtRaw string
	)
	err := tx.QueryRowContext(ctx, `
		SELECT id, doc_no, debt_amount FROM biz_document
		WHERE tenant_id = ? AND doc_type = ? AND source_doc_id = ? AND deleted_at IS NULL
		ORDER BY id DESC LIMIT 1`, doc.TenantID, courierFeeDocType, doc.ID).
		Scan(&feeID, &feeNo, &debtRaw)
	switch {
	case isNoRows(err):
		return nil
	case err != nil:
		return fmt.Errorf("find courier fee bill: %w", err)
	}

	debt, err := dec.FromDB(debtRaw)
	if err != nil {
		return err
	}
	if debt.LessThan(doc.ShippingFee) {
		return invalidState("快递运费应付单 " + feeNo + " 已付款，请先作废或反审核对应的付款单")
	}
	var allocated int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM fin_payment_allocation a
		JOIN fin_payment p ON p.tenant_id = a.tenant_id AND p.id = a.payment_id
		WHERE a.tenant_id = ? AND a.bill_id = ? AND p.status = 'APPROVED' AND p.deleted_at IS NULL`,
		doc.TenantID, feeID).Scan(&allocated); err != nil {
		return fmt.Errorf("check courier fee allocations: %w", err)
	}
	if allocated > 0 {
		return invalidState("快递运费应付单 " + feeNo + " 已被付款单核销，请先作废或反审核付款单")
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE biz_document SET status = 'VOID', deleted_at = CURRENT_TIMESTAMP(3)
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, doc.TenantID, feeID); err != nil {
		return fmt.Errorf("void courier fee bill: %w", err)
	}
	return nil
}

func isNoRows(err error) bool {
	return err == sql.ErrNoRows
}
