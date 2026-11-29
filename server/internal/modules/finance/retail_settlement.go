package finance

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/modules/purchasing"
)

// retailSourceDocType returns the fin_payment.source_doc_type of a settlement.
func retailSourceDocType(isReturn bool) string {
	if isReturn {
		return purchasing.DocTypeRetailReturn
	}
	return purchasing.DocTypeRetailSale
}

// accountTypeForPaymentMethod maps a retail payment method to the fin_account
// type used when the caller did not choose an account. An empty result means
// "any enabled account".
func accountTypeForPaymentMethod(method string) string {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case purchasing.PaymentCash:
		return AccountCash
	case purchasing.PaymentWechat:
		return AccountWeChat
	case purchasing.PaymentAlipay:
		return AccountAlipay
	case purchasing.PaymentBank, "CARD":
		return AccountBank
	default:
		return ""
	}
}

// retailPaymentType maps a settlement direction to fin_payment.payment_type:
// a sale receives money, a return refunds it.
func retailPaymentType(isReturn bool) string {
	if isReturn {
		return TypePayment
	}
	return TypeReceipt
}

// RecordRetailSettlementTx writes the finance side of an approved retail
// sale/return in the caller's transaction. It is idempotent: an already
// approved payment for the source document is returned without re-posting, and
// a voided one is reused and re-approved so a document re-approval keeps the
// same payment id. No AR/AP allocation is created because the counter is paid
// immediately.
func (s *Service) RecordRetailSettlementTx(ctx context.Context, tx *sql.Tx, tenantID int64, actor audit.Actor, in purchasing.RetailSettlementInput) (int64, int64, error) {
	actor.TenantID = tenantID
	if in.DocumentID <= 0 {
		return 0, 0, apperr.Validation("retail settlement requires a document id")
	}
	amount := dec.Round(in.Amount, dec.ScaleAmount)
	if !amount.IsPositive() {
		return 0, 0, apperr.Validation("retail settlement amount must be > 0")
	}
	sourceDocType := retailSourceDocType(in.Return)

	existing, err := s.store.FindPaymentBySourceTx(ctx, tx, tenantID, in.DocumentID, sourceDocType)
	switch {
	case err == nil:
	case errors.Is(err, ErrNotFound):
		existing = nil
	default:
		return 0, 0, mapStoreError(err)
	}
	if existing != nil && existing.Status == StatusApproved {
		return existing.AccountID, existing.ID, nil
	}

	account, err := s.lockRetailAccount(ctx, tx, tenantID, in)
	if err != nil {
		return 0, 0, err
	}

	now := s.now.Now()
	approvedBy := actor.UserID
	docDate := dateOnly(in.DocDate)
	remark := "零售单 " + strings.TrimSpace(in.DocNo)
	paymentType := retailPaymentType(in.Return)

	var payment *Payment
	var before any
	if existing != nil {
		// Reuse the voided payment so clients keep a stable link.
		before = toPaymentSummary(*existing)
		existing.AccountID = account.ID
		existing.Amount = amount
		existing.DocDate = docDate
		existing.Remark = remark
		existing.Status = StatusApproved
		existing.ApprovedBy = &approvedBy
		existing.ApprovedAt = &now
		if err := s.store.UpdateRetailPaymentTx(ctx, tx, existing, existing.ApprovedBy, existing.ApprovedAt); err != nil {
			return 0, 0, mapStoreError(err)
		}
		existing.Version++
		payment = existing
	} else {
		docNo, err := s.store.NextDocNo(ctx, tx, tenantID, paymentType, docDate.Format("200601"), docPrefix(paymentType))
		if err != nil {
			return 0, 0, internal(err)
		}
		payment = &Payment{
			ID:            s.store.NextID(),
			TenantID:      tenantID,
			DocNo:         docNo,
			PaymentType:   paymentType,
			AccountID:     account.ID,
			SourceDocID:   in.DocumentID,
			SourceDocType: sourceDocType,
			Amount:        amount,
			DocDate:       docDate,
			Status:        StatusApproved,
			Remark:        remark,
			CreatedBy:     actor.UserID,
			ApprovedBy:    &approvedBy,
			ApprovedAt:    &now,
			Version:       0,
		}
		if err := s.store.InsertRetailPaymentTx(ctx, tx, payment); err != nil {
			return 0, 0, internal(err)
		}
	}

	balance := account.Balance
	if in.Return {
		// A refund may exceed the current cash balance (the sale proceeds were
		// already banked/spent); the account is deliberately allowed to go
		// negative rather than blocking a legitimate return.
		balance = balance.Sub(amount)
	} else {
		balance = balance.Add(amount)
	}
	if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, account.ID, balance); err != nil {
		return 0, 0, mapStoreError(err)
	}

	action := audit.ActionCreate
	if existing != nil {
		action = audit.ActionUpdate
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: action, EntityType: "fin_payment", EntityID: payment.ID,
		Before: before, After: toPaymentSummary(*payment),
	}); err != nil {
		return 0, 0, internal(err)
	}
	return account.ID, payment.ID, nil
}

// lockRetailAccount resolves and locks the settlement account. An explicit id
// wins; otherwise the first enabled account matching the payment method is
// used, falling back to any enabled account.
func (s *Service) lockRetailAccount(ctx context.Context, tx *sql.Tx, tenantID int64, in purchasing.RetailSettlementInput) (Account, error) {
	accountID := in.AccountID
	if accountID == 0 {
		resolved, err := s.store.ResolveDefaultAccount(ctx, tx, tenantID, accountTypeForPaymentMethod(in.PaymentMethod))
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return Account{}, apperr.Validation("请先配置可用的资金账户")
			}
			return Account{}, mapStoreError(err)
		}
		accountID = resolved.ID
	}
	accounts, err := s.store.LockAccounts(ctx, tx, tenantID, []int64{accountID})
	if err != nil {
		return Account{}, mapStoreError(err)
	}
	account, ok := accounts[accountID]
	if !ok {
		return Account{}, apperr.Validation("资金账户不存在")
	}
	if !account.Enabled {
		return Account{}, apperr.Validation("资金账户已停用")
	}
	return account, nil
}

// ReverseRetailSettlementTx voids the retail settlement payment of a document
// and restores its account balance. It is idempotent: a missing or already
// void payment is a no-op, and the balance is only adjusted while the payment
// is still approved.
func (s *Service) ReverseRetailSettlementTx(ctx context.Context, tx *sql.Tx, tenantID, documentID int64, actor audit.Actor) error {
	actor.TenantID = tenantID
	if documentID <= 0 {
		return nil
	}
	var payment *Payment
	for _, docType := range []string{purchasing.DocTypeRetailSale, purchasing.DocTypeRetailReturn} {
		found, err := s.store.FindPaymentBySourceTx(ctx, tx, tenantID, documentID, docType)
		if err == nil {
			payment = found
			break
		}
		if !errors.Is(err, ErrNotFound) {
			return mapStoreError(err)
		}
	}
	if payment == nil || payment.Status != StatusApproved {
		return nil
	}

	accounts, err := s.store.LockAccounts(ctx, tx, tenantID, []int64{payment.AccountID})
	if err != nil {
		return mapStoreError(err)
	}
	account := accounts[payment.AccountID]
	balance := account.Balance
	if payment.PaymentType == TypeReceipt {
		balance = balance.Sub(payment.Amount)
	} else {
		balance = balance.Add(payment.Amount)
	}
	if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, payment.AccountID, balance); err != nil {
		return mapStoreError(err)
	}

	before := toPaymentSummary(*payment)
	payment.Status = StatusVoid
	payment.ApprovedBy = nil
	payment.ApprovedAt = nil
	if err := s.store.UpdatePaymentStatus(ctx, tx, payment, nil, nil); err != nil {
		return mapStoreError(err)
	}
	payment.Version++
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionVoid, EntityType: "fin_payment", EntityID: payment.ID,
		Before: before, After: toPaymentSummary(*payment),
	}); err != nil {
		return internal(err)
	}
	return nil
}
