package finance

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// Service implements finance use cases.
type Service struct {
	store   *Store
	catalog PartnerCatalog
	now     clock.Clock
	audit   *audit.Writer
	signer  FileURLSigner
}

// FileURLSigner builds a signed, server-relative content URL for a file.
type FileURLSigner func(tenantID, fileID int64) (url string, expiresAt string)

// SetFileURLSigner wires signed URLs for receipt/payment voucher attachments.
func (s *Service) SetFileURLSigner(signer FileURLSigner) { s.signer = signer }

// NewService builds the finance service.
func NewService(store *Store, catalog PartnerCatalog, now clock.Clock) *Service {
	if now == nil {
		now = clock.System{}
	}
	return &Service{
		store:   store,
		catalog: catalog,
		now:     now,
		audit:   audit.New(store.ids, now),
	}
}

// ListAccounts returns a page of accounts within the account scope.
func (s *Service) ListAccounts(ctx context.Context, tenantID int64, caps *authx.Capabilities, f AccountFilter, page httpx.Pagination) ([]AccountDTO, int64, error) {
	ids, restricted := scope.AccountIDs(caps, ScopeAccount)
	accounts, total, err := s.store.ListAccounts(ctx, tenantID, ids, restricted, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	out := make([]AccountDTO, 0, len(accounts))
	for _, acc := range accounts {
		out = append(out, toAccountDTO(acc))
	}
	return out, total, nil
}

// GetAccount loads one account after enforcing the account scope.
func (s *Service) GetAccount(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*AccountDTO, error) {
	if err := ensureAccountScope(caps, id); err != nil {
		return nil, err
	}
	acc, err := s.store.GetAccount(ctx, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	dto := toAccountDTO(*acc)
	return &dto, nil
}

// CreateAccount inserts an account. The opening balance equals initial_amount
// and only approved finance documents may change it afterwards.
func (s *Service) CreateAccount(ctx context.Context, actor audit.Actor, in AccountInput) (*AccountDTO, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.AccountType = strings.ToUpper(strings.TrimSpace(in.AccountType))
	if in.Name == "" {
		return nil, apperr.Validation("name is required")
	}
	if len(in.Name) > 64 {
		return nil, apperr.Validation("name is too long")
	}
	if err := ValidateAccountType(in.AccountType); err != nil {
		return nil, err
	}
	initial := decimal.Zero
	if in.InitialAmount != nil {
		initial = dec.Round(*in.InitialAmount, dec.ScaleAmount)
	}
	if initial.IsNegative() {
		return nil, apperr.Validation("initial_amount must be >= 0")
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	taken, err := s.store.AccountNameTaken(ctx, actor.TenantID, in.Name, 0)
	if err != nil {
		return nil, internal(err)
	}
	if taken {
		return nil, apperr.Conflict("account name already exists")
	}

	acc := &Account{
		ID:            s.store.NextID(),
		TenantID:      actor.TenantID,
		Name:          in.Name,
		AccountType:   in.AccountType,
		InitialAmount: initial,
		Balance:       initial,
		Enabled:       enabled,
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.InsertAccount(ctx, tx, acc); err != nil {
		return nil, internal(err)
	}
	dto := toAccountDTO(*acc)
	actor.TenantID = acc.TenantID
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "fin_account", EntityID: acc.ID, After: dto,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &dto, nil
}

// UpdateAccount updates name/type/enabled. initial_amount and balance are
// locked; providing a different initial_amount is rejected.
func (s *Service) UpdateAccount(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in AccountInput) (*AccountDTO, error) {
	if err := ensureAccountScope(caps, id); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.AccountType = strings.ToUpper(strings.TrimSpace(in.AccountType))
	if in.Name == "" {
		return nil, apperr.Validation("name is required")
	}
	if len(in.Name) > 64 {
		return nil, apperr.Validation("name is too long")
	}
	if err := ValidateAccountType(in.AccountType); err != nil {
		return nil, err
	}
	existing, err := s.store.GetAccount(ctx, actor.TenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	if in.InitialAmount != nil && !in.InitialAmount.Equal(existing.InitialAmount) {
		return nil, apperr.Validation("initial_amount cannot be changed after creation")
	}
	taken, err := s.store.AccountNameTaken(ctx, actor.TenantID, in.Name, id)
	if err != nil {
		return nil, internal(err)
	}
	if taken {
		return nil, apperr.Conflict("account name already exists")
	}
	updated := *existing
	updated.Name = in.Name
	updated.AccountType = in.AccountType
	if in.Enabled != nil {
		updated.Enabled = *in.Enabled
	}

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.UpdateAccount(ctx, tx, &updated); err != nil {
		return nil, mapStoreError(err)
	}
	before := toAccountDTO(*existing)
	after := toAccountDTO(updated)
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "fin_account", EntityID: id,
		Before: before, After: after,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &after, nil
}

func ensureAccountScope(caps *authx.Capabilities, id int64) error {
	ids, restricted := scope.AccountIDs(caps, ScopeAccount)
	if !scope.Contains(ids, restricted, id) {
		return apperr.NotFound("account not found")
	}
	return nil
}
