package finance

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// PartnerStatementPartnerDTO is the partner snapshot on a ledger or statement.
type PartnerStatementPartnerDTO struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	PartnerType string `json:"partner_type"`
}

// PartnerLedgerPeriodDTO is the queried ledger window. Empty bounds mean the
// query is unbounded on that side.
type PartnerLedgerPeriodDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// PartnerLedgerRowDTO is one immutable approved movement with its running
// balance. Type is the document type or payment type.
type PartnerLedgerRowDTO struct {
	Date        string `json:"date"`
	DocNo       string `json:"doc_no"`
	Type        string `json:"type"`
	DocType     string `json:"doc_type,omitempty"`
	PaymentType string `json:"payment_type,omitempty"`
	SourceKind  string `json:"source_kind"` // DOCUMENT / PAYMENT
	Summary     string `json:"summary"`
	Increase    string `json:"increase"`
	Decrease    string `json:"decrease"`
	Balance     string `json:"balance"`
	SourceID    string `json:"source_id"`
}

// PartnerLedgerDTO is the partner ledger read model.
type PartnerLedgerDTO struct {
	Partner        PartnerStatementPartnerDTO `json:"partner"`
	Period         PartnerLedgerPeriodDTO     `json:"period"`
	OpeningBalance string                     `json:"opening_balance"`
	IncreaseTotal  string                     `json:"increase_total"`
	DecreaseTotal  string                     `json:"decrease_total"`
	ClosingBalance string                     `json:"closing_balance"`
	Rows           []PartnerLedgerRowDTO      `json:"rows"`
}

// PartnerStatementSummaryDTO is a statement list/approval row.
type PartnerStatementSummaryDTO struct {
	ID             string                     `json:"id"`
	Partner        PartnerStatementPartnerDTO `json:"partner"`
	Period         string                     `json:"period"`
	PeriodStart    string                     `json:"period_start"`
	PeriodEnd      string                     `json:"period_end"`
	OpeningBalance string                     `json:"opening_balance"`
	IncreaseTotal  string                     `json:"increase_total"`
	DecreaseTotal  string                     `json:"decrease_total"`
	ClosingBalance string                     `json:"closing_balance"`
	LineCount      int                        `json:"line_count"`
	Status         string                     `json:"status"`
	GeneratedAt    string                     `json:"generated_at"`
	ApprovedBy     *string                    `json:"approved_by"`
	ApprovedAt     *string                    `json:"approved_at"`
}

// PartnerStatementDetailDTO adds the immutable line snapshot.
type PartnerStatementDetailDTO struct {
	PartnerStatementSummaryDTO
	Lines []PartnerStatementLine `json:"lines"`
}

// EnsurePartnerStatementsDTO reports the backfill result.
type EnsurePartnerStatementsDTO struct {
	GeneratedCount int    `json:"generated_count"`
	PartnerCount   int    `json:"partner_count"`
	ThroughPeriod  string `json:"through_period"`
}

// PartnerLedger returns the chronological partner ledger plus the opening and
// closing balance around the requested range. The full history is loaded so
// the opening balance is always correct even when the range is paged.
func (s *Service) PartnerLedger(ctx context.Context, tenantID int64, caps *authx.Capabilities, partnerID int64, f LedgerFilter, page httpx.Pagination) (*PartnerLedgerDTO, int64, error) {
	ids, restricted := scope.PartnerIDs(caps, ScopeARAP)
	if !scope.Contains(ids, restricted, partnerID) {
		return nil, 0, apperr.NotFound("partner not found")
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return nil, 0, apperr.Validation("to must be on or after from")
	}
	partner, err := s.store.GetPartnerInfo(ctx, s.store.db, tenantID, partnerID)
	if err != nil {
		return nil, 0, mapStoreError(err)
	}
	moves, err := s.store.PartnerMovements(ctx, s.store.db, tenantID, partnerID, partner.PartnerType, nil)
	if err != nil {
		return nil, 0, internal(err)
	}

	opening, rows, closing, increase, decrease := partnerLedgerSequence(moves, f.From, f.To)
	// Newest first; each row already carries the balance after that movement.
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	total := int64(len(rows))
	out := &PartnerLedgerDTO{
		Partner:        partnerInfoDTO(*partner),
		Period:         partnerLedgerPeriod(f.From, f.To),
		OpeningBalance: dec.FormatAmount(opening),
		IncreaseTotal:  dec.FormatAmount(increase),
		DecreaseTotal:  dec.FormatAmount(decrease),
		ClosingBalance: dec.FormatAmount(closing),
		Rows:           make([]PartnerLedgerRowDTO, 0, len(rows)),
	}
	start := page.Offset()
	if start > len(rows) {
		start = len(rows)
	}
	end := start + page.PageSize
	if end > len(rows) {
		end = len(rows)
	}
	for _, row := range rows[start:end] {
		out.Rows = append(out.Rows, toPartnerLedgerRowDTO(row))
	}
	return out, total, nil
}

// EnsurePartnerStatements backfills every missing monthly statement from each
// partner's first activity through the month before now. Existing statements
// (pending or approved) are never modified; generation is idempotent through
// the unique (tenant, partner, period) key.
func (s *Service) EnsurePartnerStatements(ctx context.Context, tenantID int64, caps *authx.Capabilities) (*EnsurePartnerStatementsDTO, error) {
	now := s.now.Now()
	currentMonth := partnerStatementMonthStart(now)
	through := partnerStatementAddMonths(currentMonth, -1)
	partnerIDs, restricted := scope.PartnerIDs(caps, ScopeARAP)

	partners, err := s.store.PartnerStatementCandidates(ctx, tenantID, partnerIDs, restricted, currentMonth)
	if err != nil {
		return nil, internal(err)
	}

	generated := 0
	partnerCount := 0
	for _, partner := range partners {
		n, err := s.ensurePartnerStatementsForPartner(ctx, tenantID, partner, currentMonth, through)
		if err != nil {
			return nil, internal(err)
		}
		if n < 0 {
			continue // no relevant activity for this partner type
		}
		generated += n
		partnerCount++
	}
	return &EnsurePartnerStatementsDTO{
		GeneratedCount: generated,
		PartnerCount:   partnerCount,
		ThroughPeriod:  through.Format("2006-01"),
	}, nil
}

// ensurePartnerStatementsForPartner runs in its own transaction. It returns -1
// when the partner has no relevant movement before the cutoff.
func (s *Service) ensurePartnerStatementsForPartner(ctx context.Context, tenantID int64, partner PartnerInfo, before, through time.Time) (int, error) {
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	moves, err := s.store.PartnerMovements(ctx, tx, tenantID, partner.ID, partner.PartnerType, &before)
	if err != nil {
		return 0, err
	}
	if len(moves) == 0 {
		return -1, nil
	}
	existing, err := s.store.PartnerStatementClosings(ctx, tx, tenantID, partner.ID)
	if err != nil {
		return 0, err
	}

	months := partnerStatementMonths(moves[0].DocDate, through, partnerStatementMaxMonths)
	prevClosing, hasPrev := partnerStatementLatestClosingBefore(existing, months[0])
	generated := 0
	for _, month := range months {
		period := month.Format("2006-01")
		if closing, ok := existing[period]; ok {
			prevClosing = closing
			hasPrev = true
			continue
		}
		opening := partnerStatementOpening(moves, month)
		if hasPrev {
			opening = prevClosing
		}
		monthMoves := partnerStatementMovesInMonth(moves, month)
		increase, decrease, closing := partnerStatementMonthTotals(opening, monthMoves)
		lines := partnerStatementLines(monthMoves, opening)
		rawLines, err := json.Marshal(lines)
		if err != nil {
			return 0, err
		}
		st := &PartnerStatement{
			ID:             s.store.NextID(),
			TenantID:       tenantID,
			PartnerID:      partner.ID,
			PartnerName:    partner.Name,
			PartnerCode:    partner.Code,
			PartnerType:    partner.PartnerType,
			Period:         period,
			PeriodStart:    month,
			PeriodEnd:      partnerStatementMonthEnd(month),
			OpeningBalance: opening,
			IncreaseTotal:  increase,
			DecreaseTotal:  decrease,
			ClosingBalance: closing,
			LineCount:      len(lines),
			Status:         PartnerStatementStatusPending,
			LinesJSON:      string(rawLines),
			GeneratedAt:    s.now.Now(),
		}
		inserted, err := s.store.InsertPartnerStatement(ctx, tx, st)
		if err != nil {
			return 0, err
		}
		if inserted {
			generated++
		}
		prevClosing = closing
		hasPrev = true
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return generated, nil
}

// ListPartnerStatements returns a page of statement headers within scope.
func (s *Service) ListPartnerStatements(ctx context.Context, tenantID int64, caps *authx.Capabilities, f PartnerStatementFilter, page httpx.Pagination) ([]PartnerStatementSummaryDTO, int64, error) {
	f.Period = strings.TrimSpace(f.Period)
	if f.Period != "" && !partnerStatementValidPeriod(f.Period) {
		return nil, 0, apperr.Validation("period must be YYYY-MM")
	}
	f.Status = strings.ToUpper(strings.TrimSpace(f.Status))
	switch f.Status {
	case "", PartnerStatementStatusPending, PartnerStatementStatusApproved:
	default:
		return nil, 0, apperr.Validation("status must be PENDING or APPROVED")
	}
	partnerIDs, restricted := scope.PartnerIDs(caps, ScopeARAP)
	statements, total, err := s.store.ListPartnerStatements(ctx, tenantID, partnerIDs, restricted, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	out := make([]PartnerStatementSummaryDTO, 0, len(statements))
	for _, st := range statements {
		out = append(out, toPartnerStatementSummary(st))
	}
	return out, total, nil
}

// GetPartnerStatement returns one statement with its parsed line snapshot.
func (s *Service) GetPartnerStatement(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*PartnerStatementDetailDTO, error) {
	st, err := s.store.GetPartnerStatement(ctx, s.store.db, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	partnerIDs, restricted := scope.PartnerIDs(caps, ScopeARAP)
	if !scope.Contains(partnerIDs, restricted, st.PartnerID) {
		return nil, apperr.NotFound("statement not found")
	}
	detail, err := toPartnerStatementDetail(*st)
	if err != nil {
		return nil, internal(err)
	}
	return detail, nil
}

// ApprovePartnerStatement moves one PENDING statement to APPROVED. The line
// snapshot is never recalculated or rewritten.
func (s *Service) ApprovePartnerStatement(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64) (*PartnerStatementDetailDTO, error) {
	st, err := s.store.GetPartnerStatement(ctx, s.store.db, actor.TenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	partnerIDs, restricted := scope.PartnerIDs(caps, ScopeARAP)
	if !scope.Contains(partnerIDs, restricted, st.PartnerID) {
		return nil, apperr.NotFound("statement not found")
	}
	if _, err := partnerStatementApprove(st.Status); err != nil {
		return nil, err
	}
	before := toPartnerStatementSummary(*st)

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	approvedAt := s.now.Now()
	moved, err := s.store.ApprovePartnerStatement(ctx, tx, actor.TenantID, id, actor.UserID, approvedAt)
	if err != nil {
		return nil, internal(err)
	}
	if !moved {
		return nil, invalidState("statement was already approved")
	}
	updated, err := s.store.GetPartnerStatement(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	after := toPartnerStatementSummary(*updated)
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action:     audit.ActionApprove,
		EntityType: "biz_partner_statement",
		EntityID:   id,
		Before:     before,
		After:      after,
	}); err != nil {
		return nil, internal(err)
	}
	detail, err := toPartnerStatementDetail(*updated)
	if err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return detail, nil
}

// partnerStatementMovesInMonth filters the sorted history to [month, next).
func partnerStatementMovesInMonth(moves []PartnerMovement, month time.Time) []PartnerMovement {
	start := partnerStatementMonthStart(month)
	end := partnerStatementAddMonths(start, 1)
	out := make([]PartnerMovement, 0)
	for _, m := range moves {
		on := dateOnly(m.DocDate)
		if !on.Before(start) && on.Before(end) {
			out = append(out, m)
		}
	}
	return out
}

// partnerStatementLatestClosingBefore finds the newest existing statement
// strictly before start and returns its closing balance.
func partnerStatementLatestClosingBefore(existing map[string]decimal.Decimal, start time.Time) (decimal.Decimal, bool) {
	startPeriod := partnerStatementMonthStart(start)
	best := ""
	var closing decimal.Decimal
	found := false
	for period, value := range existing {
		periodStart, ok := partnerStatementPeriodStart(period)
		if !ok || !periodStart.Before(startPeriod) {
			continue
		}
		if !found || period > best {
			best = period
			closing = value
			found = true
		}
	}
	return closing, found
}

// partnerStatementPeriodStart parses a YYYY-MM period into its first day.
func partnerStatementPeriodStart(period string) (time.Time, bool) {
	if !partnerStatementValidPeriod(period) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01", period, time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// partnerStatementValidPeriod reports whether p is a YYYY-MM string.
func partnerStatementValidPeriod(p string) bool {
	if len(p) != 7 || p[4] != '-' {
		return false
	}
	year, err := strconv.Atoi(p[:4])
	if err != nil || year < 1 {
		return false
	}
	month, err := strconv.Atoi(p[5:])
	if err != nil || month < 1 || month > 12 {
		return false
	}
	return true
}

func partnerInfoDTO(p PartnerInfo) PartnerStatementPartnerDTO {
	return PartnerStatementPartnerDTO{
		ID:          idString(p.ID),
		Code:        p.Code,
		Name:        p.Name,
		PartnerType: p.PartnerType,
	}
}

func partnerLedgerPeriod(from, to *time.Time) PartnerLedgerPeriodDTO {
	out := PartnerLedgerPeriodDTO{}
	if from != nil {
		out.From = dateOnly(*from).Format("2006-01-02")
	}
	if to != nil {
		out.To = dateOnly(*to).Format("2006-01-02")
	}
	return out
}

func toPartnerLedgerRowDTO(row partnerLedgerRow) PartnerLedgerRowDTO {
	out := PartnerLedgerRowDTO{
		Date:       row.Movement.DocDate.UTC().Format("2006-01-02"),
		DocNo:      row.Movement.DocNo,
		Type:       row.Movement.MoveType,
		SourceKind: row.Movement.SourceKind,
		Summary:    row.Movement.Summary,
		Increase:   dec.FormatAmount(row.Movement.Increase),
		Decrease:   dec.FormatAmount(row.Movement.Decrease),
		Balance:    dec.FormatAmount(row.Balance),
		SourceID:   idString(row.Movement.SourceID),
	}
	if row.Movement.SourceKind == "PAYMENT" {
		out.PaymentType = row.Movement.MoveType
	} else {
		out.DocType = row.Movement.MoveType
	}
	return out
}

func toPartnerStatementSummary(st PartnerStatement) PartnerStatementSummaryDTO {
	out := PartnerStatementSummaryDTO{
		ID: idString(st.ID),
		Partner: PartnerStatementPartnerDTO{
			ID:          idString(st.PartnerID),
			Code:        st.PartnerCode,
			Name:        st.PartnerName,
			PartnerType: st.PartnerType,
		},
		Period:         st.Period,
		PeriodStart:    st.PeriodStart.UTC().Format("2006-01-02"),
		PeriodEnd:      st.PeriodEnd.UTC().Format("2006-01-02"),
		OpeningBalance: dec.FormatAmount(st.OpeningBalance),
		IncreaseTotal:  dec.FormatAmount(st.IncreaseTotal),
		DecreaseTotal:  dec.FormatAmount(st.DecreaseTotal),
		ClosingBalance: dec.FormatAmount(st.ClosingBalance),
		LineCount:      st.LineCount,
		Status:         st.Status,
		GeneratedAt:    st.GeneratedAt.UTC().Format(time.RFC3339),
	}
	if st.ApprovedBy != nil {
		v := idString(*st.ApprovedBy)
		out.ApprovedBy = &v
	}
	if st.ApprovedAt != nil {
		v := st.ApprovedAt.UTC().Format(time.RFC3339)
		out.ApprovedAt = &v
	}
	return out
}

func toPartnerStatementDetail(st PartnerStatement) (*PartnerStatementDetailDTO, error) {
	out := &PartnerStatementDetailDTO{
		PartnerStatementSummaryDTO: toPartnerStatementSummary(st),
		Lines:                      make([]PartnerStatementLine, 0),
	}
	if strings.TrimSpace(st.LinesJSON) != "" {
		if err := json.Unmarshal([]byte(st.LinesJSON), &out.Lines); err != nil {
			return nil, err
		}
	}
	// The stored snapshot stays chronological for audit; the detail view shows
	// the latest line first like every other ledger screen.
	sort.SliceStable(out.Lines, func(i, j int) bool {
		if out.Lines[i].Date != out.Lines[j].Date {
			return out.Lines[i].Date > out.Lines[j].Date
		}
		return out.Lines[i].DocNo > out.Lines[j].DocNo
	})
	return out, nil
}
