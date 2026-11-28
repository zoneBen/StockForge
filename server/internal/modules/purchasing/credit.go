package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
)

// PartnerCredit returns the customer's credit limit and current open AR.
func (s *Store) PartnerCredit(ctx context.Context, q queryer, tenantID, partnerID int64) (decimal.Decimal, decimal.Decimal, error) {
	var limitRaw string
	err := q.QueryRowContext(ctx, `
		SELECT credit_limit FROM md_partner
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, partnerID).Scan(&limitRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return decimal.Zero, decimal.Zero, nil
	}
	if err != nil {
		return decimal.Zero, decimal.Zero, fmt.Errorf("load partner credit: %w", err)
	}
	var outstandingRaw string
	if err := q.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(debt_amount), 0) FROM biz_document
		WHERE tenant_id = ? AND partner_id = ? AND deleted_at IS NULL
		  AND status IN ('APPROVED', 'COMPLETED', 'PARTIALLY_COMPLETED')
		  AND doc_type IN ('SALES_DELIVERY', 'SALES_RETURN', 'RETAIL_SALE')
		  AND debt_amount > 0`, tenantID, partnerID).Scan(&outstandingRaw); err != nil {
		return decimal.Zero, decimal.Zero, fmt.Errorf("load partner AR: %w", err)
	}
	limit, err := dec.FromDB(limitRaw)
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	outstanding, err := dec.FromDB(outstandingRaw)
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	return limit, outstanding, nil
}

// checkCreditLimit blocks a sales delivery that would exceed the customer's
// credit limit unless the approver holds sales.credit.override.
func (s *Service) checkCreditLimit(ctx context.Context, tx *sql.Tx, doc *Document, caps *authx.Capabilities) error {
	if doc.PartnerID == 0 {
		return nil
	}
	limit, outstanding, err := s.store.PartnerCredit(ctx, tx, doc.TenantID, doc.PartnerID)
	if err != nil {
		return internal(err)
	}
	if !creditExceeded(limit, outstanding, doc.TotalAmount) {
		return nil
	}
	if caps != nil && caps.Has(PermCreditOverride) {
		return nil
	}
	return apperr.Conflict(fmt.Sprintf(
		"credit limit exceeded: outstanding %s + this document %s > limit %s; requires %s",
		dec.FormatAmount(outstanding), dec.FormatAmount(doc.TotalAmount), dec.FormatAmount(limit), PermCreditOverride))
}

// creditExceeded is a pure helper so the boundary is unit-tested.
func creditExceeded(limit, outstanding, amount decimal.Decimal) bool {
	if !limit.IsPositive() {
		return false
	}
	return outstanding.Add(amount).GreaterThan(limit)
}
