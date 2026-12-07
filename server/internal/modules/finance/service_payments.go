package finance

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
	"stockforge/server/internal/modules/masterdata"
)

// ListPayments returns a page of payments within partner and account scopes.
func (s *Service) ListPayments(ctx context.Context, tenantID int64, caps *authx.Capabilities, f PaymentFilter, page httpx.Pagination) ([]PaymentSummaryDTO, int64, error) {
	partnerIDs, pRestricted := scope.PartnerIDs(caps, ScopePayment)
	accountIDs, aRestricted := scope.AccountIDs(caps, ScopeAccount)
	payments, total, err := s.store.ListPayments(ctx, tenantID, partnerIDs, pRestricted, accountIDs, aRestricted, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	out := make([]PaymentSummaryDTO, 0, len(payments))
	for _, p := range payments {
		out = append(out, toPaymentSummary(p))
	}
	return out, total, nil
}

// PaymentType returns a payment's type for permission selection before the
// full scoped payload is loaded.
func (s *Service) PaymentType(ctx context.Context, tenantID, id int64) (string, error) {
	p, err := s.store.GetPayment(ctx, s.store.db, tenantID, id)
	if err != nil {
		return "", mapStoreError(err)
	}
	return p.PaymentType, nil
}

// GetPayment loads one payment and its allocations after scope checks.
func (s *Service) GetPayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*PaymentDTO, error) {
	p, err := s.store.GetPayment(ctx, s.store.db, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	if err := ensurePaymentScope(caps, p); err != nil {
		return nil, err
	}
	allocs, err := s.store.LoadAllocations(ctx, s.store.db, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	credits, err := s.store.LoadCredits(ctx, s.store.db, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	dto, err := s.paymentDTO(ctx, s.store.db, tenantID, p, allocs, credits)
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

// paymentDTO assembles the detail payload and signs voucher URLs.
func (s *Service) paymentDTO(ctx context.Context, q queryer, tenantID int64, p *Payment, allocs []Allocation, credits []PaymentCredit) (PaymentDTO, error) {
	attachments, err := s.store.LoadAttachments(ctx, q, tenantID, p.ID)
	if err != nil {
		return PaymentDTO{}, internal(err)
	}
	dto := toPaymentDTO(*p, allocs, credits, attachments)
	if s.signer != nil {
		for i := range dto.Attachments {
			fileID, err := strconv.ParseInt(dto.Attachments[i].FileID, 10, 64)
			if err != nil {
				continue
			}
			dto.Attachments[i].URL, dto.Attachments[i].ExpiresAt = s.signer(tenantID, fileID)
		}
	}
	return dto, nil
}

// CreatePayment inserts a DRAFT receipt, payment or fund transfer.
func (s *Service) CreatePayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in PaymentInput) (*PaymentDTO, error) {
	in, err := normalizePaymentInput(in)
	if err != nil {
		return nil, err
	}
	if err := s.validatePaymentRefs(ctx, tenantID, caps, in, true); err != nil {
		return nil, err
	}
	if err := s.validateAllocations(ctx, s.store.db, tenantID, in); err != nil {
		return nil, err
	}
	if err := s.validateCredits(ctx, s.store.db, tenantID, in); err != nil {
		return nil, err
	}
	if err := s.validateAttachments(ctx, s.store.db, tenantID, in.AttachmentFileIDs); err != nil {
		return nil, err
	}
	actor.TenantID = tenantID

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	docNo, err := s.store.NextDocNo(ctx, tx, tenantID, in.PaymentType,
		in.DocDate.Format("200601"), docPrefix(in.PaymentType))
	if err != nil {
		return nil, internal(err)
	}
	p := &Payment{
		ID:              s.store.NextID(),
		TenantID:        tenantID,
		DocNo:           docNo,
		PaymentType:     in.PaymentType,
		PartnerID:       in.PartnerID,
		AccountID:       in.AccountID,
		TargetAccountID: in.TargetAccountID,
		Amount:          in.Amount,
		DocDate:         in.DocDate,
		Status:          StatusDraft,
		Remark:          in.Remark,
		SerialNo:        in.SerialNo,
		CreatedBy:       actor.UserID,
		Version:         0,
	}
	if err := s.store.InsertPayment(ctx, tx, p); err != nil {
		return nil, internal(err)
	}
	if err := s.store.InsertAllocations(ctx, tx, tenantID, p.ID, in.Allocations); err != nil {
		return nil, internal(err)
	}
	if err := s.store.InsertCredits(ctx, tx, tenantID, p.ID, in.Credits); err != nil {
		return nil, internal(err)
	}
	if err := s.store.InsertAttachments(ctx, tx, tenantID, p.ID, in.AttachmentFileIDs); err != nil {
		return nil, internal(err)
	}
	partnerName, accountName, targetName := s.lookupNames(ctx, tenantID, caps, p)
	p.PartnerName, p.AccountName, p.TargetName = partnerName, accountName, targetName
	allocs, err := s.store.LoadAllocations(ctx, tx, tenantID, p.ID)
	if err != nil {
		return nil, internal(err)
	}
	credits, err := s.store.LoadCredits(ctx, tx, tenantID, p.ID)
	if err != nil {
		return nil, internal(err)
	}
	dto, err := s.paymentDTO(ctx, tx, tenantID, p, allocs, credits)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "fin_payment", EntityID: p.ID, After: dto,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &dto, nil
}

// UpdatePayment replaces a DRAFT's content and allocations.
func (s *Service) UpdatePayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64, in PaymentInput) (*PaymentDTO, error) {
	actor.TenantID = tenantID
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	existing, err := s.store.LockPayment(ctx, tx, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	if err := ensurePaymentScope(caps, existing); err != nil {
		return nil, err
	}
	if existing.Status != StatusDraft {
		return nil, invalidState("only a draft payment can be edited")
	}
	if in.Version != existing.Version {
		return nil, apperr.VersionConflict("payment was modified by another user")
	}
	if strings.TrimSpace(in.PaymentType) == "" {
		in.PaymentType = existing.PaymentType
	}
	in, err = normalizePaymentInput(in)
	if err != nil {
		return nil, err
	}
	if in.PaymentType != existing.PaymentType {
		return nil, apperr.Validation("payment_type cannot be changed")
	}
	if err := s.validatePaymentRefs(ctx, tenantID, caps, in, true); err != nil {
		return nil, err
	}
	if err := s.validateAllocations(ctx, tx, tenantID, in); err != nil {
		return nil, err
	}
	if err := s.validateCredits(ctx, tx, tenantID, in); err != nil {
		return nil, err
	}
	if err := s.validateAttachments(ctx, tx, tenantID, in.AttachmentFileIDs); err != nil {
		return nil, err
	}

	if err := s.store.DeleteAllocations(ctx, tx, tenantID, id); err != nil {
		return nil, internal(err)
	}
	if err := s.store.InsertAllocations(ctx, tx, tenantID, id, in.Allocations); err != nil {
		return nil, internal(err)
	}
	if err := s.store.DeleteCredits(ctx, tx, tenantID, id); err != nil {
		return nil, internal(err)
	}
	if err := s.store.InsertCredits(ctx, tx, tenantID, id, in.Credits); err != nil {
		return nil, internal(err)
	}
	if err := s.store.DeleteAttachments(ctx, tx, tenantID, id); err != nil {
		return nil, internal(err)
	}
	if err := s.store.InsertAttachments(ctx, tx, tenantID, id, in.AttachmentFileIDs); err != nil {
		return nil, internal(err)
	}
	updated := *existing
	updated.PartnerID = in.PartnerID
	updated.AccountID = in.AccountID
	updated.TargetAccountID = in.TargetAccountID
	updated.Amount = in.Amount
	updated.DocDate = in.DocDate
	updated.PartnerID = in.PartnerID
	updated.Remark = in.Remark
	updated.SerialNo = in.SerialNo
	if err := s.store.UpdatePaymentContent(ctx, tx, &updated, existing.Version); err != nil {
		return nil, mapStoreError(err)
	}
	partnerName, accountName, targetName := s.lookupNames(ctx, tenantID, caps, &updated)
	updated.PartnerName, updated.AccountName, updated.TargetName = partnerName, accountName, targetName
	allocs, err := s.store.LoadAllocations(ctx, tx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	credits, err := s.store.LoadCredits(ctx, tx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	before := toPaymentSummary(*existing)
	after, err := s.paymentDTO(ctx, tx, tenantID, &updated, allocs, credits)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "fin_payment", EntityID: id,
		Before: before, After: after,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &after, nil
}

// SubmitPayment is a compatibility no-op: receipts/payments approve directly
// from DRAFT, so submit returns the unchanged document.
func (s *Service) SubmitPayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*PaymentDTO, error) {
	return s.GetPayment(ctx, tenantID, caps, id)
}

// ApprovePayment posts account balances and bill allocations atomically.
func (s *Service) ApprovePayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*PaymentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionApprove)
}

// UnapprovePayment reverses an approved payment back to DRAFT.
func (s *Service) UnapprovePayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*PaymentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionUnapprove)
}

// VoidPayment voids a draft or approved payment, reversing when approved.
func (s *Service) VoidPayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*PaymentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionVoid)
}

func (s *Service) transition(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64, action string) (*PaymentDTO, error) {
	actor.TenantID = tenantID
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	p, err := s.store.LockPayment(ctx, tx, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	if err := ensurePaymentScope(caps, p); err != nil {
		return nil, err
	}
	next, err := EnsureAction(p.Status, action)
	if err != nil {
		return nil, err
	}
	allocs, err := s.store.LoadAllocations(ctx, tx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	credits, err := s.store.LoadCredits(ctx, tx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	before := toPaymentSummary(*p)

	now := s.now.Now()
	switch action {
	case ActionApprove:
		if err := s.applyApproval(ctx, tx, tenantID, p, allocs, credits); err != nil {
			return nil, err
		}
		owner := actor.UserID
		p.ApprovedBy = &owner
		p.ApprovedAt = &now
	case ActionUnapprove:
		if err := s.applyReversal(ctx, tx, tenantID, p, allocs, credits); err != nil {
			return nil, err
		}
		p.ApprovedBy = nil
		p.ApprovedAt = nil
	case ActionVoid:
		if p.Status == StatusApproved {
			if err := s.applyReversal(ctx, tx, tenantID, p, allocs, credits); err != nil {
				return nil, err
			}
		}
		p.ApprovedBy = nil
		p.ApprovedAt = nil
	}
	p.Status = next
	if err := s.store.UpdatePaymentStatus(ctx, tx, p, p.ApprovedBy, p.ApprovedAt); err != nil {
		return nil, mapStoreError(err)
	}
	p.Version++

	persisted, err := s.store.GetPayment(ctx, tx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	// Re-read allocations so the response reflects the just-updated bill
	// paid/open amounts rather than the pre-transition snapshot.
	allocs, err = s.store.LoadAllocations(ctx, tx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	credits, err = s.store.LoadCredits(ctx, tx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	after, err := s.paymentDTO(ctx, tx, tenantID, persisted, allocs, credits)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: auditAction(action), EntityType: "fin_payment", EntityID: id,
		Before: before, After: after,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &after, nil
}

// applyApproval validates balances and locked bills, then writes balances and
// allocation effects. Account rows are locked in ascending id order.
func (s *Service) applyApproval(ctx context.Context, tx *sql.Tx, tenantID int64, p *Payment, allocs []Allocation, credits []PaymentCredit) error {
	accounts, err := s.lockPaymentAccounts(ctx, tx, tenantID, p)
	if err != nil {
		return err
	}
	src := accounts[p.AccountID]
	if !src.Enabled {
		return apperr.Validation("account is disabled")
	}
	var target Account
	if p.PaymentType == TypeTransfer {
		target = accounts[p.TargetAccountID]
		if !target.Enabled {
			return apperr.Validation("target account is disabled")
		}
		if src.Balance.LessThan(p.Amount) {
			return apperr.Validation("insufficient balance in "+src.Name).WithField("amount",
				"balance "+dec.FormatAmount(src.Balance)+", amount "+dec.FormatAmount(p.Amount))
		}
	} else if p.PaymentType == TypePayment && src.Balance.LessThan(p.Amount) {
		return apperr.Validation("insufficient balance in "+src.Name).WithField("amount",
			"balance "+dec.FormatAmount(src.Balance)+", amount "+dec.FormatAmount(p.Amount))
	}

	newBills, err := s.lockAndValidateBillEffects(ctx, tx, tenantID, p, allocs, credits, 1)
	if err != nil {
		return err
	}

	switch p.PaymentType {
	case TypeReceipt:
		if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, p.AccountID, src.Balance.Add(p.Amount)); err != nil {
			return mapStoreError(err)
		}
	case TypePayment:
		if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, p.AccountID, src.Balance.Sub(p.Amount)); err != nil {
			return mapStoreError(err)
		}
	case TypeTransfer:
		if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, p.AccountID, src.Balance.Sub(p.Amount)); err != nil {
			return mapStoreError(err)
		}
		if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, p.TargetAccountID, target.Balance.Add(p.Amount)); err != nil {
			return mapStoreError(err)
		}
	}
	return s.writeBills(ctx, tx, tenantID, newBills)
}

// applyReversal undoes account and bill effects. Reversals are allowed to
// drive an account negative so an approved document can always be undone.
func (s *Service) applyReversal(ctx context.Context, tx *sql.Tx, tenantID int64, p *Payment, allocs []Allocation, credits []PaymentCredit) error {
	accounts, err := s.lockPaymentAccounts(ctx, tx, tenantID, p)
	if err != nil {
		return err
	}
	src := accounts[p.AccountID]
	newBills, err := s.lockAndValidateBillEffects(ctx, tx, tenantID, p, allocs, credits, -1)
	if err != nil {
		return err
	}

	switch p.PaymentType {
	case TypeReceipt:
		if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, p.AccountID, src.Balance.Sub(p.Amount)); err != nil {
			return mapStoreError(err)
		}
	case TypePayment:
		if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, p.AccountID, src.Balance.Add(p.Amount)); err != nil {
			return mapStoreError(err)
		}
	case TypeTransfer:
		target := accounts[p.TargetAccountID]
		if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, p.AccountID, src.Balance.Add(p.Amount)); err != nil {
			return mapStoreError(err)
		}
		if err := s.store.UpdateAccountBalance(ctx, tx, tenantID, p.TargetAccountID, target.Balance.Sub(p.Amount)); err != nil {
			return mapStoreError(err)
		}
	}
	return s.writeBills(ctx, tx, tenantID, newBills)
}

// lockAndValidateBillEffects locks cash allocations and return-credit targets,
// then returns the post-effect paid/debt pairs. sign +1 approves, -1 reverses.
func (s *Service) lockAndValidateBillEffects(ctx context.Context, tx *sql.Tx, tenantID int64, p *Payment, allocs []Allocation, credits []PaymentCredit, sign int) (map[int64]OpenBill, error) {
	if p.PaymentType == TypeTransfer || (len(allocs) == 0 && len(credits) == 0) {
		return nil, nil
	}
	ids := make([]int64, 0, len(allocs)+len(credits)*2)
	for _, a := range allocs {
		ids = append(ids, a.BillID)
	}
	for _, c := range credits {
		ids = append(ids, c.ReturnBillID, c.TargetBillID)
	}
	bills, err := s.store.LoadBills(ctx, tx, tenantID, ids, true)
	if err != nil {
		return nil, internal(err)
	}
	family := FamilyForPaymentType(p.PaymentType)
	signValue := decimal.NewFromInt(int64(sign))
	out := make(map[int64]OpenBill, len(bills))
	for id, bill := range bills {
		out[id] = bill
	}

	for _, a := range allocs {
		bill, ok := bills[a.BillID]
		if !ok {
			return nil, apperr.Validation("allocation bill not found")
		}
		if sign > 0 {
			if err := ValidateBillMatch(bill, p.PartnerID, family); err != nil {
				return nil, err
			}
			if err := ValidateAllocationAgainstBill(bill, a.Amount); err != nil {
				return nil, err
			}
		}
		current := out[a.BillID]
		current.PaidAmount = current.PaidAmount.Add(a.Amount.Mul(signValue))
		current.DebtAmount = current.DebtAmount.Sub(a.Amount.Mul(signValue))
		if current.PaidAmount.IsNegative() {
			return nil, apperr.Conflict("bill allocation state is inconsistent")
		}
		out[a.BillID] = current
	}

	creditByReturn := make(map[int64]decimal.Decimal, len(credits))
	creditByTarget := make(map[int64]decimal.Decimal, len(credits))
	for _, c := range credits {
		ret, ok := bills[c.ReturnBillID]
		if !ok {
			return nil, apperr.Validation("退货抵扣的退货单不存在")
		}
		target, ok := bills[c.TargetBillID]
		if !ok {
			return nil, apperr.Validation("退货抵扣的目标账单不存在")
		}
		if sign > 0 {
			if err := ValidateBillMatch(ret, p.PartnerID, family); err != nil {
				return nil, err
			}
			if err := ValidateBillMatch(target, p.PartnerID, family); err != nil {
				return nil, err
			}
			if !ret.DebtAmount.IsNegative() {
				return nil, apperr.Validation("退货单 " + ret.DocNo + " 没有可抵扣金额")
			}
			creditByReturn[ret.ID] = creditByReturn[ret.ID].Add(c.Amount)
			if creditByReturn[ret.ID].GreaterThan(ret.DebtAmount.Neg()) {
				return nil, apperr.Validation("退货抵扣超过退货单 " + ret.DocNo + " 的可抵扣金额")
			}
			if !target.OpenDebt.IsPositive() {
				return nil, apperr.Validation("目标账单 " + target.DocNo + " 没有可核销金额")
			}
			creditByTarget[target.ID] = creditByTarget[target.ID].Add(c.Amount)
		}

		creditDelta := c.Amount.Mul(signValue)
		targetCurrent := out[c.TargetBillID]
		targetCurrent.PaidAmount = targetCurrent.PaidAmount.Add(creditDelta)
		targetCurrent.DebtAmount = targetCurrent.DebtAmount.Sub(creditDelta)
		if targetCurrent.PaidAmount.IsNegative() {
			return nil, apperr.Conflict("bill credit state is inconsistent")
		}
		out[c.TargetBillID] = targetCurrent

		returnCurrent := out[c.ReturnBillID]
		returnCurrent.DebtAmount = returnCurrent.DebtAmount.Add(creditDelta)
		out[c.ReturnBillID] = returnCurrent
	}

	if sign > 0 {
		for targetID, credit := range creditByTarget {
			cash := decimal.Zero
			for _, a := range allocs {
				if a.BillID == targetID {
					cash = cash.Add(a.Amount)
				}
			}
			if cash.Add(credit).GreaterThan(bills[targetID].OpenDebt) {
				return nil, apperr.Validation("账单 " + bills[targetID].DocNo + " 的核销加退货抵扣超过未结金额")
			}
		}
	}
	return out, nil
}

func (s *Service) writeBills(ctx context.Context, tx *sql.Tx, tenantID int64, bills map[int64]OpenBill) error {
	for billID, bill := range bills {
		if err := s.store.UpdateBillAllocation(ctx, tx, tenantID, billID, bill.PaidAmount, bill.DebtAmount); err != nil {
			return mapStoreError(err)
		}
	}
	return nil
}

func (s *Service) lockPaymentAccounts(ctx context.Context, tx *sql.Tx, tenantID int64, p *Payment) (map[int64]Account, error) {
	ids := []int64{p.AccountID}
	if p.PaymentType == TypeTransfer {
		ids = append(ids, p.TargetAccountID)
	}
	accounts, err := s.store.LockAccounts(ctx, tx, tenantID, ids)
	if err != nil {
		return nil, mapStoreError(err)
	}
	return accounts, nil
}

// normalizePaymentInput validates shape/type/amount/allocations without DB.
func normalizePaymentInput(in PaymentInput) (PaymentInput, error) {
	in.PaymentType = strings.ToUpper(strings.TrimSpace(in.PaymentType))
	switch in.PaymentType {
	case TypeReceipt, TypePayment, TypeTransfer:
	default:
		return in, apperr.Validation("payment_type must be RECEIPT, PAYMENT or TRANSFER_FUND")
	}
	if strings.TrimSpace(in.Remark) != "" && len(in.Remark) > 500 {
		return in, apperr.Validation("remark is too long")
	}
	in.Remark = strings.TrimSpace(in.Remark)
	in.SerialNo = strings.TrimSpace(in.SerialNo)
	if len([]rune(in.SerialNo)) > 64 {
		return in, apperr.Validation("serial_no is too long")
	}
	fileIDs := make([]int64, 0, len(in.AttachmentFileIDs))
	seenFiles := make(map[int64]struct{}, len(in.AttachmentFileIDs))
	for _, fileID := range in.AttachmentFileIDs {
		if fileID <= 0 {
			return in, apperr.Validation("attachment_file_ids contains an invalid id")
		}
		if _, dup := seenFiles[fileID]; dup {
			continue
		}
		seenFiles[fileID] = struct{}{}
		fileIDs = append(fileIDs, fileID)
	}
	if len(fileIDs) > MaxPaymentAttachments {
		return in, apperr.Validation("too many voucher attachments")
	}
	in.AttachmentFileIDs = fileIDs
	if in.DocDate.IsZero() {
		return in, apperr.Validation("doc_date is required")
	}
	in.DocDate = dateOnly(in.DocDate)
	amount, err := ValidateAmount(in.Amount, "amount")
	if err != nil {
		return in, err
	}
	in.Amount = amount
	if in.AccountID <= 0 {
		return in, apperr.Validation("account_id is required")
	}
	if in.PaymentType == TypeTransfer {
		if in.PartnerID != 0 {
			return in, apperr.Validation("partner_id is not allowed for TRANSFER_FUND")
		}
		if in.TargetAccountID <= 0 {
			return in, apperr.Validation("target_account_id is required for TRANSFER_FUND")
		}
		if in.TargetAccountID == in.AccountID {
			return in, apperr.Validation("target_account_id must differ from account_id")
		}
		if len(in.Allocations) > 0 {
			return in, apperr.Validation("allocations are not allowed for TRANSFER_FUND")
		}
	} else {
		if in.TargetAccountID != 0 {
			return in, apperr.Validation("target_account_id is only allowed for TRANSFER_FUND")
		}
		if in.PartnerID <= 0 {
			return in, apperr.Validation("partner_id is required")
		}
	}
	rounded := make([]AllocationInput, 0, len(in.Allocations))
	for _, a := range in.Allocations {
		rounded = append(rounded, AllocationInput{BillID: a.BillID, Amount: dec.Round(a.Amount, dec.ScaleAmount)})
	}
	in.Allocations = rounded
	if err := ValidateAllocationTotals(in.Amount, in.Allocations); err != nil {
		return in, err
	}
	roundedCredits := make([]PaymentCreditInput, 0, len(in.Credits))
	for i, c := range in.Credits {
		if c.ReturnBillID <= 0 || c.TargetBillID <= 0 {
			return in, apperr.Validation("credits[" + strconv.Itoa(i) + "].bill_id is invalid")
		}
		amount := dec.Round(c.Amount, dec.ScaleAmount)
		if !amount.IsPositive() {
			return in, apperr.Validation("credits[" + strconv.Itoa(i) + "].amount must be > 0")
		}
		roundedCredits = append(roundedCredits, PaymentCreditInput{
			ReturnBillID: c.ReturnBillID,
			TargetBillID: c.TargetBillID,
			Amount:       amount,
		})
	}
	if in.PaymentType == TypeTransfer && len(roundedCredits) > 0 {
		return in, apperr.Validation("credits are not allowed for TRANSFER_FUND")
	}
	in.Credits = roundedCredits
	return in, nil
}

// validatePaymentRefs validates partner type/enabled/scopes and account state.
func (s *Service) validatePaymentRefs(ctx context.Context, tenantID int64, caps *authx.Capabilities, in PaymentInput, requireEnabled bool) error {
	if err := ensureAccountScope(caps, in.AccountID); err != nil {
		return err
	}
	if in.TargetAccountID != 0 {
		if err := ensureAccountScope(caps, in.TargetAccountID); err != nil {
			return err
		}
	}
	if in.PartnerID != 0 {
		if s.catalog == nil {
			return apperr.Internal("master data catalog is not configured")
		}
		partnerIDs, restricted := scope.PartnerIDs(caps, ScopePayment)
		if !scope.Contains(partnerIDs, restricted, in.PartnerID) {
			return apperr.NotFound("partner not found")
		}
		partner, err := s.catalog.GetPartner(ctx, tenantID, caps, in.PartnerID)
		if err != nil {
			return err
		}
		if !partner.Enabled {
			return apperr.Validation("partner is disabled")
		}
		switch in.PaymentType {
		case TypeReceipt:
			if partner.PartnerType != masterdata.PartnerCustomer && partner.PartnerType != masterdata.PartnerBoth {
				return apperr.Validation("receipt partner must be a CUSTOMER or BOTH")
			}
		case TypePayment:
			if partner.PartnerType != masterdata.PartnerSupplier && partner.PartnerType != masterdata.PartnerBoth {
				return apperr.Validation("payment partner must be a SUPPLIER or BOTH")
			}
		}
	}
	acc, err := s.store.GetAccount(ctx, tenantID, in.AccountID)
	if err != nil {
		return mapStoreError(err)
	}
	if requireEnabled && !acc.Enabled {
		return apperr.Validation("account is disabled")
	}
	if in.TargetAccountID != 0 {
		target, err := s.store.GetAccount(ctx, tenantID, in.TargetAccountID)
		if err != nil {
			return mapStoreError(err)
		}
		if requireEnabled && !target.Enabled {
			return apperr.Validation("target account is disabled")
		}
	}
	return nil
}

// validateAllocations loads bills (without locks) and validates partner/type/
// status/open-debt. Approval repeats this under FOR UPDATE.
func (s *Service) validateAllocations(ctx context.Context, q queryer, tenantID int64, in PaymentInput) error {
	if len(in.Allocations) == 0 {
		return nil
	}
	if in.PaymentType == TypeTransfer {
		return apperr.Validation("allocations are not allowed for TRANSFER_FUND")
	}
	ids := make([]int64, 0, len(in.Allocations))
	for _, a := range in.Allocations {
		ids = append(ids, a.BillID)
	}
	bills, err := s.store.LoadBills(ctx, q, tenantID, ids, false)
	if err != nil {
		return internal(err)
	}
	family := FamilyForPaymentType(in.PaymentType)
	for _, a := range in.Allocations {
		bill, ok := bills[a.BillID]
		if !ok {
			return apperr.Validation("allocation bill not found")
		}
		if err := ValidateBillMatch(bill, in.PartnerID, family); err != nil {
			return err
		}
		if err := ValidateAllocationAgainstBill(bill, a.Amount); err != nil {
			return err
		}
	}
	return nil
}

// validateCredits checks return-credit rows before the transaction: the
// return must carry a negative open amount and the target must be a positive
// bill of the same partner/family. Cash plus credits may not exceed the
// target's open debt.
// validateAttachments checks every voucher file id belongs to a live file of
// the tenant before the row is referenced.
func (s *Service) validateAttachments(ctx context.Context, q queryer, tenantID int64, fileIDs []int64) error {
	if len(fileIDs) == 0 {
		return nil
	}
	count, err := s.store.CountLiveFiles(ctx, q, tenantID, fileIDs)
	if err != nil {
		return internal(err)
	}
	if count != len(uniqueSorted(fileIDs)) {
		return apperr.Validation("凭证附件不存在或已删除").WithField("attachment_file_ids", "invalid file")
	}
	return nil
}

func (s *Service) validateCredits(ctx context.Context, q queryer, tenantID int64, in PaymentInput) error {
	if len(in.Credits) == 0 {
		return nil
	}
	if in.PaymentType == TypeTransfer {
		return apperr.Validation("credits are not allowed for TRANSFER_FUND")
	}
	family := FamilyForPaymentType(in.PaymentType)
	ids := make([]int64, 0, len(in.Credits)*2)
	for _, c := range in.Credits {
		ids = append(ids, c.ReturnBillID, c.TargetBillID)
	}
	bills, err := s.store.LoadBills(ctx, q, tenantID, ids, false)
	if err != nil {
		return internal(err)
	}
	cashByBill := make(map[int64]decimal.Decimal, len(in.Allocations))
	for _, a := range in.Allocations {
		cashByBill[a.BillID] = cashByBill[a.BillID].Add(a.Amount)
	}
	creditByReturn := make(map[int64]decimal.Decimal, len(in.Credits))
	creditByTarget := make(map[int64]decimal.Decimal, len(in.Credits))
	for _, c := range in.Credits {
		ret, ok := bills[c.ReturnBillID]
		if !ok {
			return apperr.Validation("退货抵扣的退货单不存在")
		}
		target, ok := bills[c.TargetBillID]
		if !ok {
			return apperr.Validation("退货抵扣的目标账单不存在")
		}
		if err := ValidateBillMatch(ret, in.PartnerID, family); err != nil {
			return err
		}
		if err := ValidateBillMatch(target, in.PartnerID, family); err != nil {
			return err
		}
		if !ret.DebtAmount.IsNegative() {
			return apperr.Validation("退货单 " + ret.DocNo + " 没有可抵扣金额")
		}
		creditByReturn[ret.ID] = creditByReturn[ret.ID].Add(c.Amount)
		if creditByReturn[ret.ID].GreaterThan(ret.DebtAmount.Neg()) {
			return apperr.Validation("退货抵扣超过退货单 " + ret.DocNo + " 的可抵扣金额")
		}
		if !target.OpenDebt.IsPositive() {
			return apperr.Validation("目标账单 " + target.DocNo + " 没有可核销金额")
		}
		creditByTarget[target.ID] = creditByTarget[target.ID].Add(c.Amount)
	}
	for targetID, credit := range creditByTarget {
		if cashByBill[targetID].Add(credit).GreaterThan(bills[targetID].OpenDebt) {
			return apperr.Validation("账单 " + bills[targetID].DocNo + " 的核销加退货抵扣超过未结金额")
		}
	}
	return nil
}

func (s *Service) lookupNames(ctx context.Context, tenantID int64, caps *authx.Capabilities, p *Payment) (partnerName, accountName, targetName string) {
	acc, err := s.store.GetAccount(ctx, tenantID, p.AccountID)
	if err == nil {
		accountName = acc.Name
	}
	if p.TargetAccountID != 0 {
		if target, err := s.store.GetAccount(ctx, tenantID, p.TargetAccountID); err == nil {
			targetName = target.Name
		}
	}
	if p.PartnerID != 0 && s.catalog != nil {
		if partner, err := s.catalog.GetPartner(ctx, tenantID, caps, p.PartnerID); err == nil {
			partnerName = partner.Name
		}
	}
	return partnerName, accountName, targetName
}

func ensurePaymentScope(caps *authx.Capabilities, p *Payment) error {
	if p.PartnerID != 0 {
		ids, restricted := scope.PartnerIDs(caps, ScopePayment)
		if !scope.Contains(ids, restricted, p.PartnerID) {
			return apperr.NotFound("payment not found")
		}
	}
	if err := ensureAccountScope(caps, p.AccountID); err != nil {
		return err
	}
	if p.TargetAccountID != 0 {
		if err := ensureAccountScope(caps, p.TargetAccountID); err != nil {
			return err
		}
	}
	return nil
}

func docPrefix(paymentType string) string {
	switch paymentType {
	case TypeReceipt:
		return "SK"
	case TypePayment:
		return "FK"
	case TypeTransfer:
		return "ZZ"
	default:
		return "SK"
	}
}

func auditAction(action string) string {
	switch action {
	case ActionApprove:
		return audit.ActionApprove
	case ActionUnapprove:
		return audit.ActionUnapprove
	case ActionVoid:
		return audit.ActionVoid
	default:
		return action
	}
}
