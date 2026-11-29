package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
)

// PermAccountAdjust gates manual balance corrections.
const PermAccountAdjust = "finance.account.adjust"

// Adjustment statuses.
const (
	AdjustmentApproved = "APPROVED"
	AdjustmentReversed = "REVERSED"
)

// AccountAdjustment is one immutable signed balance correction.
type AccountAdjustment struct {
	ID            int64
	TenantID      int64
	DocNo         string
	AccountID     int64
	AccountName   string
	Amount        decimal.Decimal
	BalanceBefore decimal.Decimal
	BalanceAfter  decimal.Decimal
	Reason        string
	Status        string
	ReversesID    int64
	ReversedBy    int64
	CreatedBy     int64
	CreatedAt     time.Time
}

// AccountAdjustmentDTO is the client-facing correction row.
type AccountAdjustmentDTO struct {
	ID            string `json:"id"`
	DocNo         string `json:"doc_no"`
	AccountID     string `json:"account_id"`
	AccountName   string `json:"account_name"`
	Amount        string `json:"amount"`
	Direction     string `json:"direction"`
	BalanceBefore string `json:"balance_before"`
	BalanceAfter  string `json:"balance_after"`
	Reason        string `json:"reason"`
	Status        string `json:"status"`
	ReversesID    string `json:"reverses_id,omitempty"`
	ReversedBy    string `json:"reversed_by,omitempty"`
	CreatedBy     string `json:"created_by"`
	CreatedAt     string `json:"created_at"`
}

func toAdjustmentDTO(a AccountAdjustment) AccountAdjustmentDTO {
	dir := "IN"
	if a.Amount.IsNegative() {
		dir = "OUT"
	}
	out := AccountAdjustmentDTO{
		ID:            idString(a.ID),
		DocNo:         a.DocNo,
		AccountID:     idString(a.AccountID),
		AccountName:   a.AccountName,
		Amount:        dec.FormatAmount(a.Amount.Abs()),
		Direction:     dir,
		BalanceBefore: dec.FormatAmount(a.BalanceBefore),
		BalanceAfter:  dec.FormatAmount(a.BalanceAfter),
		Reason:        a.Reason,
		Status:        a.Status,
		CreatedBy:     idString(a.CreatedBy),
		CreatedAt:     a.CreatedAt.UTC().Format(time.RFC3339),
	}
	if a.ReversesID != 0 {
		out.ReversesID = idString(a.ReversesID)
	}
	if a.ReversedBy != 0 {
		out.ReversedBy = idString(a.ReversedBy)
	}
	return out
}

// AdjustAccount appends a signed correction and updates the cached balance in
// one transaction. Positive amount increases the balance.
func (s *Service) AdjustAccount(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, accountID int64, amount decimal.Decimal, reason string) (*AccountAdjustmentDTO, error) {
	if err := ensureAccountScope(caps, accountID); err != nil {
		return nil, err
	}
	amount = dec.Round(amount, dec.ScaleAmount)
	if amount.IsZero() {
		return nil, apperr.Validation("amount must not be zero")
	}
	if amount.Abs().GreaterThan(decimal.NewFromInt(1_000_000_000_000)) {
		return nil, apperr.Validation("amount is too large")
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 2 {
		return nil, apperr.Validation("reason is required")
	}
	if len([]rune(reason)) > 500 {
		return nil, apperr.Validation("reason is longer than 500 characters")
	}

	now := s.now.Now()
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	account, err := s.store.LockAccount(ctx, tx, actor.TenantID, accountID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("account not found")
		}
		return nil, internal(err)
	}
	if !account.Enabled {
		return nil, apperr.Validation("account is disabled")
	}
	before := account.Balance
	after := dec.Round(before.Add(amount), dec.ScaleAmount)
	if after.IsNegative() {
		return nil, apperr.Validation("correction would make the account balance negative")
	}

	id := s.store.NextID()
	docNo, err := s.store.NextDocNo(ctx, tx, actor.TenantID, "ACCOUNT_ADJUST", now.UTC().Format("200601"), "TZ")
	if err != nil {
		return nil, internal(err)
	}
	row := AccountAdjustment{
		ID: id, TenantID: actor.TenantID, DocNo: docNo, AccountID: accountID,
		AccountName: account.Name, Amount: amount, BalanceBefore: before,
		BalanceAfter: after, Reason: reason, Status: AdjustmentApproved,
		CreatedBy: actor.UserID, CreatedAt: now,
	}
	if err := s.store.InsertAdjustment(ctx, tx, row); err != nil {
		return nil, internal(err)
	}
	if err := s.store.SetAccountBalance(ctx, tx, actor.TenantID, accountID, after); err != nil {
		return nil, internal(err)
	}
	dto := toAdjustmentDTO(row)
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "fin_account_adjustment",
		EntityID: id, After: dto,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &dto, nil
}

// ReverseAdjustment appends the opposite correction and marks the original
// row as reversed. Reversals cannot themselves be reversed.
func (s *Service) ReverseAdjustment(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, adjustmentID int64, reason string) (*AccountAdjustmentDTO, error) {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 2 {
		return nil, apperr.Validation("reason is required")
	}
	if len([]rune(reason)) > 500 {
		return nil, apperr.Validation("reason is longer than 500 characters")
	}

	now := s.now.Now()
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	original, err := s.store.LockAdjustment(ctx, tx, actor.TenantID, adjustmentID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("adjustment not found")
		}
		return nil, internal(err)
	}
	if err := ensureAccountScope(caps, original.AccountID); err != nil {
		return nil, err
	}
	if original.Status != AdjustmentApproved {
		return nil, apperr.Conflict("adjustment is already reversed")
	}
	if original.ReversesID != 0 {
		return nil, apperr.Validation("a reversal cannot be reversed")
	}

	account, err := s.store.LockAccount(ctx, tx, actor.TenantID, original.AccountID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("account not found")
		}
		return nil, internal(err)
	}
	before := account.Balance
	amount := original.Amount.Neg()
	after := dec.Round(before.Add(amount), dec.ScaleAmount)
	if after.IsNegative() {
		return nil, apperr.Validation("reversal would make the account balance negative")
	}

	id := s.store.NextID()
	docNo, err := s.store.NextDocNo(ctx, tx, actor.TenantID, "ACCOUNT_ADJUST", now.UTC().Format("200601"), "TZ")
	if err != nil {
		return nil, internal(err)
	}
	row := AccountAdjustment{
		ID: id, TenantID: actor.TenantID, DocNo: docNo, AccountID: original.AccountID,
		AccountName: account.Name, Amount: amount, BalanceBefore: before,
		BalanceAfter: after, Reason: "冲正：" + reason, Status: AdjustmentApproved,
		ReversesID: original.ID, CreatedBy: actor.UserID, CreatedAt: now,
	}
	if err := s.store.InsertAdjustment(ctx, tx, row); err != nil {
		return nil, internal(err)
	}
	if err := s.store.MarkAdjustmentReversed(ctx, tx, actor.TenantID, original.ID, id); err != nil {
		return nil, internal(err)
	}
	if err := s.store.SetAccountBalance(ctx, tx, actor.TenantID, original.AccountID, after); err != nil {
		return nil, internal(err)
	}
	dto := toAdjustmentDTO(row)
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "fin_account_adjustment",
		EntityID: id, After: dto,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &dto, nil
}

// ListAdjustments returns signed corrections for one account, newest first.
func (s *Service) ListAdjustments(ctx context.Context, tenantID int64, caps *authx.Capabilities, accountID int64, page httpx.Pagination) ([]AccountAdjustmentDTO, int64, error) {
	if err := ensureAccountScope(caps, accountID); err != nil {
		return nil, 0, err
	}
	rows, total, err := s.store.ListAdjustments(ctx, tenantID, accountID, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	out := make([]AccountAdjustmentDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAdjustmentDTO(row))
	}
	return out, total, nil
}

/* ------------------------------------------------------------------ */
/* Store                                                              */
/* ------------------------------------------------------------------ */

// LockAccount loads and locks one live account for a correction.
func (s *Store) LockAccount(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*Account, error) {
	acc, err := scanAccount(tx.QueryRowContext(ctx, accountSelect+`
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL FOR UPDATE`, tenantID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

// SetAccountBalance writes the cached balance inside a correction tx.
func (s *Store) SetAccountBalance(ctx context.Context, tx *sql.Tx, tenantID, accountID int64, balance decimal.Decimal) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE fin_account SET balance = ? WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		balance.StringFixed(dec.ScaleAmount), tenantID, accountID); err != nil {
		return fmt.Errorf("update account balance: %w", err)
	}
	return nil
}

// InsertAdjustment appends one signed correction row.
func (s *Store) InsertAdjustment(ctx context.Context, tx *sql.Tx, row AccountAdjustment) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO fin_account_adjustment
		    (id, tenant_id, doc_no, account_id, amount, balance_before, balance_after,
		     reason, status, reverses_id, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID, row.TenantID, row.DocNo, row.AccountID,
		row.Amount.StringFixed(dec.ScaleAmount),
		row.BalanceBefore.StringFixed(dec.ScaleAmount),
		row.BalanceAfter.StringFixed(dec.ScaleAmount),
		row.Reason, row.Status, nullableID(row.ReversesID), row.CreatedBy, row.CreatedAt); err != nil {
		return fmt.Errorf("insert account adjustment: %w", err)
	}
	return nil
}

// LockAdjustment loads and locks one correction row.
func (s *Store) LockAdjustment(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*AccountAdjustment, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT a.id, a.tenant_id, a.doc_no, a.account_id, COALESCE(acc.name, ''),
		       a.amount, a.balance_before, a.balance_after, a.reason, a.status,
		       COALESCE(a.reverses_id, 0), COALESCE(a.reversed_by, 0),
		       a.created_by, a.created_at
		FROM fin_account_adjustment a
		LEFT JOIN fin_account acc ON acc.tenant_id = a.tenant_id AND acc.id = a.account_id
		WHERE a.tenant_id = ? AND a.id = ?
		FOR UPDATE`, tenantID, id)
	out, err := scanAdjustment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// MarkAdjustmentReversed flags the original row with its reversal id.
func (s *Store) MarkAdjustmentReversed(ctx context.Context, tx *sql.Tx, tenantID, id, reversedBy int64) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE fin_account_adjustment SET status = ?, reversed_by = ?
		WHERE tenant_id = ? AND id = ?`,
		AdjustmentReversed, reversedBy, tenantID, id); err != nil {
		return fmt.Errorf("mark adjustment reversed: %w", err)
	}
	return nil
}

// ListAdjustments pages corrections for one account.
func (s *Store) ListAdjustments(ctx context.Context, tenantID, accountID int64, page httpx.Pagination) ([]AccountAdjustment, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM fin_account_adjustment
		WHERE tenant_id = ? AND account_id = ?`, tenantID, accountID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count account adjustments: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.tenant_id, a.doc_no, a.account_id, COALESCE(acc.name, ''),
		       a.amount, a.balance_before, a.balance_after, a.reason, a.status,
		       COALESCE(a.reverses_id, 0), COALESCE(a.reversed_by, 0),
		       a.created_by, a.created_at
		FROM fin_account_adjustment a
		LEFT JOIN fin_account acc ON acc.tenant_id = a.tenant_id AND acc.id = a.account_id
		WHERE a.tenant_id = ? AND a.account_id = ?
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT ? OFFSET ?`, tenantID, accountID, page.PageSize, (page.Page-1)*page.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list account adjustments: %w", err)
	}
	defer rows.Close()
	out := make([]AccountAdjustment, 0, page.PageSize)
	for rows.Next() {
		row, err := scanAdjustment(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func scanAdjustment(scanner interface{ Scan(dest ...any) error }) (AccountAdjustment, error) {
	var (
		row                    AccountAdjustment
		amount, before, after  string
		reversesID, reversedBy int64
	)
	if err := scanner.Scan(&row.ID, &row.TenantID, &row.DocNo, &row.AccountID,
		&row.AccountName, &amount, &before, &after, &row.Reason, &row.Status,
		&reversesID, &reversedBy, &row.CreatedBy, &row.CreatedAt); err != nil {
		return row, err
	}
	var err error
	if row.Amount, err = dec.FromDB(amount); err != nil {
		return row, err
	}
	if row.BalanceBefore, err = dec.FromDB(before); err != nil {
		return row, err
	}
	if row.BalanceAfter, err = dec.FromDB(after); err != nil {
		return row, err
	}
	row.ReversesID, row.ReversedBy = reversesID, reversedBy
	return row, nil
}

// AccountLedgerMerged returns approved payments and balance corrections in
// chronological order, together with the opening balance before the range.
// BalanceBefore/After are filled by the service while walking the full range.
func (s *Store) AccountLedgerMerged(ctx context.Context, tenantID, accountID int64, partnerIDs []string, restricted bool, f LedgerFilter) ([]LedgerRow, decimal.Decimal, error) {
	account, err := s.GetAccount(ctx, tenantID, accountID)
	if err != nil {
		return nil, decimal.Zero, err
	}

	paymentWhere := []string{
		"p.tenant_id = ?", "p.deleted_at IS NULL", "p.status = 'APPROVED'",
		"(p.account_id = ? OR (p.payment_type = 'TRANSFER_FUND' AND p.target_account_id = ?))",
	}
	paymentArgs := []any{tenantID, accountID, accountID}
	appendIn(&paymentWhere, &paymentArgs, "p.partner_id", partnerIDs, restricted)
	paymentSQL := strings.Join(paymentWhere, " AND ")

	// Opening balance = account initial amount + every signed movement before
	// the requested start date. With no start bound the ledger begins at the
	// account's initial amount.
	opening := account.InitialAmount
	if f.From != nil {
		openingPaymentSQL := paymentSQL + " AND p.doc_date < ?"
		openingPaymentArgs := append(append([]any{}, paymentArgs...), *f.From)
		var paymentOpening string
		if err := s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(CASE
			  WHEN p.payment_type = 'RECEIPT' THEN p.amount
			  WHEN p.payment_type = 'PAYMENT' THEN -p.amount
			  WHEN p.account_id = ? THEN -p.amount
			  ELSE p.amount END), 0)
			FROM fin_payment p WHERE `+openingPaymentSQL,
			append([]any{accountID}, openingPaymentArgs...)...).Scan(&paymentOpening); err != nil {
			return nil, decimal.Zero, fmt.Errorf("sum account ledger opening: %w", err)
		}
		var adjustmentOpening string
		if err := s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(amount), 0) FROM fin_account_adjustment
			WHERE tenant_id = ? AND account_id = ? AND created_at < ?`,
			tenantID, accountID, *f.From).Scan(&adjustmentOpening); err != nil {
			return nil, decimal.Zero, fmt.Errorf("sum adjustment opening: %w", err)
		}
		paymentOpeningDec, err := dec.FromDB(paymentOpening)
		if err != nil {
			return nil, decimal.Zero, err
		}
		adjustmentOpeningDec, err := dec.FromDB(adjustmentOpening)
		if err != nil {
			return nil, decimal.Zero, err
		}
		opening = dec.Round(opening.Add(paymentOpeningDec).Add(adjustmentOpeningDec), dec.ScaleAmount)
	}

	paymentRangeSQL := paymentSQL
	paymentRangeArgs := append([]any{}, paymentArgs...)
	if f.From != nil {
		paymentRangeSQL += " AND p.doc_date >= ?"
		paymentRangeArgs = append(paymentRangeArgs, *f.From)
	}
	if f.To != nil {
		paymentRangeSQL += " AND p.doc_date <= ?"
		paymentRangeArgs = append(paymentRangeArgs, *f.To)
	}
	adjustmentRangeSQL := `SELECT a.id, a.doc_no, 'ADJUSTMENT', a.created_at, a.amount, a.reason
		FROM fin_account_adjustment a
		WHERE a.tenant_id = ? AND a.account_id = ?`
	adjustmentRangeArgs := []any{tenantID, accountID}
	if f.From != nil {
		adjustmentRangeSQL += " AND a.created_at >= ?"
		adjustmentRangeArgs = append(adjustmentRangeArgs, *f.From)
	}
	if f.To != nil {
		adjustmentRangeSQL += " AND a.created_at < DATE_ADD(?, INTERVAL 1 DAY)"
		adjustmentRangeArgs = append(adjustmentRangeArgs, *f.To)
	}

	query := `
		SELECT t.kind, t.id, t.doc_no, t.payment_type, t.occurred_at, t.partner_id,
		       t.partner_name, t.amount, t.remark
		FROM (
		  SELECT 'PAYMENT' AS kind, p.id, p.doc_no, p.payment_type,
		         TIMESTAMP(p.doc_date) AS occurred_at, p.partner_id,
		         COALESCE(mp.name, '') AS partner_name,
		         CASE
		           WHEN p.payment_type = 'RECEIPT' THEN p.amount
		           WHEN p.payment_type = 'PAYMENT' THEN -p.amount
		           WHEN p.account_id = ? THEN -p.amount
		           ELSE p.amount
		         END AS amount,
		         COALESCE(p.remark, '') AS remark,
		         p.created_at AS seq
		  FROM fin_payment p
		  LEFT JOIN md_partner mp ON mp.tenant_id = p.tenant_id AND mp.id = p.partner_id
		  WHERE ` + paymentRangeSQL + `
		  UNION ALL
		  SELECT 'ADJUSTMENT', a.id, a.doc_no, 'ADJUSTMENT', a.created_at,
		         NULL, '', a.amount, a.reason, a.created_at
		  FROM fin_account_adjustment a
		  WHERE a.tenant_id = ? AND a.account_id = ?`
	if f.From != nil {
		query += " AND a.created_at >= ?"
	}
	if f.To != nil {
		query += " AND a.created_at < DATE_ADD(?, INTERVAL 1 DAY)"
	}
	query += `
		) t
		ORDER BY t.occurred_at, t.seq, t.kind, t.id`

	args := []any{accountID}
	args = append(args, paymentRangeArgs...)
	args = append(args, adjustmentRangeArgs...)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, decimal.Zero, fmt.Errorf("list merged account ledger: %w", err)
	}
	defer rows.Close()

	out := make([]LedgerRow, 0)
	for rows.Next() {
		var (
			row       LedgerRow
			partnerID sql.NullInt64
			amountRaw string
			remark    sql.NullString
			occurred  time.Time
		)
		if err := rows.Scan(&row.SourceKind, &row.ID, &row.DocNo, &row.PaymentType,
			&occurred, &partnerID, &row.PartnerName, &amountRaw, &remark); err != nil {
			return nil, decimal.Zero, fmt.Errorf("scan merged account ledger: %w", err)
		}
		row.DocDate = occurred
		if partnerID.Valid {
			row.PartnerID = partnerID.Int64
		}
		row.Remark = remark.String
		amount, err := dec.FromDB(amountRaw)
		if err != nil {
			return nil, decimal.Zero, err
		}
		if amount.IsNegative() {
			row.Direction = "OUT"
			row.Amount = amount.Abs()
		} else {
			row.Direction = "IN"
			row.Amount = amount
		}
		out = append(out, row)
	}
	return out, opening, rows.Err()
}

/* ------------------------------------------------------------------ */
/* API                                                                 */
/* ------------------------------------------------------------------ */

type accountAdjustRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		Amount string `json:"amount" doc:"Signed decimal; positive increases the balance"`
		Reason string `json:"reason" maxLength:"500"`
	}
}

type adjustmentListRequest struct {
	ID       string `path:"id" required:"true"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type adjustmentReverseRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		Reason string `json:"reason" maxLength:"500"`
	}
}

// registerAccountAdjustments mounts manual balance correction endpoints. It is
// called from Register.
func registerAccountAdjustments(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "finance.account.adjust",
		Method:      http.MethodPost,
		Path:        "/api/v1/accounts/{id}/adjustments",
		Summary:     "Append a signed balance correction (reason required)",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountAdjust)},
	}, func(ctx context.Context, in *accountAdjustRequest) (*httpx.Item[AccountAdjustmentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		accountID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		amount, err := dec.Parse(in.Body.Amount)
		if err != nil {
			return nil, apperr.Validation("amount is invalid")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.AdjustAccount(ctx, actor, authx.CapabilitiesFrom(ctx),
			accountID, amount, in.Body.Reason)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.account.adjustments",
		Method:      http.MethodGet,
		Path:        "/api/v1/accounts/{id}/adjustments",
		Summary:     "List balance corrections for one account",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountView)},
	}, func(ctx context.Context, in *adjustmentListRequest) (*httpx.List[AccountAdjustmentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		accountID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		items, total, err := svc.ListAdjustments(ctx, tenantID,
			authx.CapabilitiesFrom(ctx), accountID, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.account.adjustment.reverse",
		Method:      http.MethodPost,
		Path:        "/api/v1/account-adjustments/{id}/reverse",
		Summary:     "Append the opposite correction and mark the original reversed",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountAdjust)},
	}, func(ctx context.Context, in *adjustmentReverseRequest) (*httpx.Item[AccountAdjustmentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.ReverseAdjustment(ctx, actor, authx.CapabilitiesFrom(ctx),
			id, in.Body.Reason)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})
}
