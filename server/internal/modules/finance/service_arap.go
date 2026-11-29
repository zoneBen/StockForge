package finance

import (
	"context"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// ListARAP returns AR/AP bill rows plus whole-set totals.
func (s *Service) ListARAP(ctx context.Context, tenantID int64, caps *authx.Capabilities, f ARAPFilter, page httpx.Pagination) (*ARAPPageDTO, int64, error) {
	f.Family = strings.ToUpper(strings.TrimSpace(f.Family))
	if f.Family != FamilyAR && f.Family != FamilyAP {
		return nil, 0, apperr.Validation("type must be AR or AP")
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return nil, 0, apperr.Validation("to must be on or after from")
	}
	partnerIDs, restricted := scope.PartnerIDs(caps, ScopeARAP)
	bills, total, totals, err := s.store.ListBills(ctx, tenantID, partnerIDs, restricted, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	rows := make([]BillDTO, 0, len(bills))
	for _, b := range bills {
		rows = append(rows, toBillDTO(b))
	}
	out := &ARAPPageDTO{
		Rows: rows,
		Totals: ARAPTotalsDTO{
			TotalAmount: dec.FormatAmount(totals.Total),
			PaidAmount:  dec.FormatAmount(totals.Paid),
			OpenDebt:    dec.FormatAmount(totals.Debt),
		},
	}
	return out, total, nil
}

// Aging returns open-debt buckets by bill date for AR or AP.
func (s *Service) Aging(ctx context.Context, tenantID int64, caps *authx.Capabilities, f AgingFilter) (*AgingResultDTO, error) {
	f.Family = strings.ToUpper(strings.TrimSpace(f.Family))
	if f.Family != FamilyAR && f.Family != FamilyAP {
		return nil, apperr.Validation("type must be AR or AP")
	}
	if f.AsOf.IsZero() {
		f.AsOf = s.now.Now()
	}
	f.AsOf = dateOnly(f.AsOf)
	partnerIDs, restricted := scope.PartnerIDs(caps, ScopeARAP)
	bills, err := s.store.AgingBills(ctx, tenantID, partnerIDs, restricted, f)
	if err != nil {
		return nil, internal(err)
	}
	partners, totals := AggregateAging(bills, f.AsOf)
	out := &AgingResultDTO{
		AsOf:     f.AsOf.Format("2006-01-02"),
		Type:     f.Family,
		Partners: make([]PartnerAgingDTO, 0, len(partners)),
		Totals:   agingDTO(totals),
	}
	for _, p := range partners {
		out.Partners = append(out.Partners, PartnerAgingDTO{
			Partner: &FinancePartnerRef{ID: idString(p.ID), Name: p.Name},
			Buckets: agingDTO(p.Values),
		})
	}
	return out, nil
}

// AccountLedger returns approved payments touching one account.
func (s *Service) AccountLedger(ctx context.Context, tenantID int64, caps *authx.Capabilities, accountID int64, f LedgerFilter, page httpx.Pagination) ([]LedgerRowDTO, int64, error) {
	if err := ensureAccountScope(caps, accountID); err != nil {
		return nil, 0, err
	}
	if _, err := s.store.GetAccount(ctx, tenantID, accountID); err != nil {
		return nil, 0, mapStoreError(err)
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return nil, 0, apperr.Validation("to must be on or after from")
	}
	partnerIDs, restricted := scope.PartnerIDs(caps, ScopePayment)
	rows, opening, err := s.store.AccountLedgerMerged(ctx, tenantID, accountID, partnerIDs, restricted, f)
	if err != nil {
		return nil, 0, internal(err)
	}
	balance := opening
	for index := range rows {
		rows[index].BalanceBefore = balance
		if rows[index].Direction == "OUT" {
			balance = dec.Round(balance.Sub(rows[index].Amount), dec.ScaleAmount)
		} else {
			balance = dec.Round(balance.Add(rows[index].Amount), dec.ScaleAmount)
		}
		rows[index].BalanceAfter = balance
	}
	// Users expect the latest movement first. Balances are already assigned in
	// chronological order, so reversing the slice preserves each row's
	// before/after pair while newest-first pagination stays stable.
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	total := int64(len(rows))
	start := (page.Page - 1) * page.PageSize
	if start > len(rows) {
		start = len(rows)
	}
	end := start + page.PageSize
	if end > len(rows) {
		end = len(rows)
	}
	out := make([]LedgerRowDTO, 0, end-start)
	for _, row := range rows[start:end] {
		out = append(out, toLedgerDTO(row))
	}
	return out, total, nil
}
