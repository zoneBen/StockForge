// Package finance implements the M2-B accounts, receipts, payments, fund
// transfers, AR/AP and account-ledger slice (docs/01 财务管理, docs/03 §6/§9).
//
// Money is always shopspring/decimal; account balances change only inside an
// approve/unapprove/void transaction. AR/AP is derived from biz_document:
// debt_amount is the signed bill total and paid_amount is maintained here.
package finance

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/modules/masterdata"
)

// Payment types stored in fin_payment.payment_type.
const (
	TypeReceipt  = "RECEIPT"
	TypePayment  = "PAYMENT"
	TypeTransfer = "TRANSFER_FUND"
)

// Payment statuses.
const (
	StatusDraft    = "DRAFT"
	StatusApproved = "APPROVED"
	StatusVoid     = "VOID"
)

// MaxPaymentAttachments caps voucher files per receipt/payment.
const MaxPaymentAttachments = 20

// Actions accepted by the payment state machine.
const (
	ActionSubmit    = "SUBMIT"
	ActionApprove   = "APPROVE"
	ActionUnapprove = "UNAPPROVE"
	ActionVoid      = "VOID"
)

// Account types.
const (
	AccountCash   = "CASH"
	AccountBank   = "BANK"
	AccountWeChat = "WECHAT"
	AccountAlipay = "ALIPAY"
	AccountOther  = "OTHER"
)

// AR/AP families.
const (
	FamilyAR = "AR"
	FamilyAP = "AP"
)

// Bill document types included in each family.
const (
	DocSalesDelivery   = "SALES_DELIVERY"
	DocSalesReturn     = "SALES_RETURN"
	DocRetailSale      = "RETAIL_SALE"
	DocPurchaseReceipt = "PURCHASE_RECEIPT"
	DocPurchaseReturn  = "PURCHASE_RETURN"
	// DocCourierFee is the synthetic payable created when a sales delivery
	// carries a shipping fee. The courier company is settled as a supplier.
	DocCourierFee = "COURIER_FEE"
)

// Policy resources (field masking) and data-scope resources.
const (
	PolicyAccount = "finance.account"
	PolicyPayment = "finance.payment"
	PolicyARAP    = "finance.ar_ap"

	ScopeAccount = "finance.account"
	ScopePayment = "finance.payment"
	ScopeARAP    = "finance.ar_ap"
)

// Permission codes.
const (
	PermPaymentView    = "finance.payment.view"
	PermPaymentCreate  = "finance.payment.create"
	PermPaymentEdit    = "finance.payment.edit"
	PermPaymentApprove = "finance.payment.approve"
	PermPaymentVoid    = "finance.payment.void"
	PermTransferCreate = "finance.transfer.create"
	PermTransferApprov = "finance.transfer.approve"
	PermAccountView    = "finance.account.view"
	PermAccountCreate  = "finance.account.create"
	PermAccountEdit    = "finance.account.edit"
	PermARAPView       = "finance.ar_ap.view"
)

// PermissionFor returns the action permission of a payment type. Transfers
// reuse the payment view/edit/void codes and have dedicated create/approve
// codes so a cashier can transfer without gaining bill-wide edit rights.
func PermissionFor(paymentType, action string) string {
	if paymentType == TypeTransfer {
		switch action {
		case "view":
			return PermPaymentView
		case "create":
			return PermTransferCreate
		case "edit":
			return PermPaymentEdit
		case "approve":
			return PermTransferApprov
		case "void":
			return PermPaymentVoid
		}
	}
	return "finance.payment." + action
}

// Account is one fin_account row.
type Account struct {
	ID            int64
	TenantID      int64
	Name          string
	AccountType   string
	InitialAmount decimal.Decimal
	Balance       decimal.Decimal
	Enabled       bool
}

// AccountInput is the validated create/update input. InitialAmount is nil on
// update when the caller did not send it; create treats nil as zero.
type AccountInput struct {
	Name          string
	AccountType   string
	InitialAmount *decimal.Decimal
	Enabled       *bool
}

// AccountDTO is the client-facing account.
type AccountDTO struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	AccountType   string `json:"account_type"`
	InitialAmount string `json:"initial_amount"`
	Balance       string `json:"balance"`
	Enabled       bool   `json:"enabled"`
}

// Payment is one fin_payment header with joined display fields.
type Payment struct {
	ID              int64
	TenantID        int64
	DocNo           string
	PaymentType     string
	PartnerID       int64
	PartnerName     string
	AccountID       int64
	AccountName     string
	TargetAccountID int64
	TargetName      string
	SourceDocID     int64
	SourceDocType   string
	Amount          decimal.Decimal
	DocDate         time.Time
	Status          string
	Remark          string
	// SerialNo is the bank/wallet transaction reference shown on receipts.
	SerialNo   string
	CreatedBy  int64
	ApprovedBy *int64
	ApprovedAt *time.Time
	CreatedAt  time.Time
	Version    int
}

// Allocation is one fin_payment_allocation row joined with its bill.
type Allocation struct {
	ID          int64
	BillID      int64
	BillDocNo   string
	BillDocType string
	BillDate    time.Time
	BillTotal   decimal.Decimal
	BillPaid    decimal.Decimal
	BillDebt    decimal.Decimal
	Amount      decimal.Decimal
}

// AllocationInput is a validated allocation supplied by the API.
type AllocationInput struct {
	BillID int64
	Amount decimal.Decimal
}

// PaymentCreditInput applies a return bill's credit to a positive bill.
type PaymentCreditInput struct {
	ReturnBillID int64
	TargetBillID int64
	Amount       decimal.Decimal
}

// PaymentCredit is one stored return-credit application.
type PaymentCredit struct {
	ID           int64
	ReturnBillID int64
	ReturnDocNo  string
	TargetBillID int64
	TargetDocNo  string
	Amount       decimal.Decimal
}

// PaymentAttachment is one voucher image/PDF linked to a payment.
type PaymentAttachment struct {
	ID          int64
	FileID      int64
	FileName    string
	ContentType string
	SizeBytes   int64
	SortOrder   int
}

// PaymentInput is the use-case input for create/update.
type PaymentInput struct {
	PaymentType       string
	PartnerID         int64
	AccountID         int64
	TargetAccountID   int64
	Amount            decimal.Decimal
	DocDate           time.Time
	Remark            string
	SerialNo          string
	AttachmentFileIDs []int64
	Version           int
	Allocations       []AllocationInput
	Credits           []PaymentCreditInput
}

// AccountFilter holds validated account-list options.
type AccountFilter struct {
	Q           string
	AccountType string
	Enabled     *bool
}

// PaymentFilter holds validated payment-list options.
type PaymentFilter struct {
	PaymentType string
	PartnerID   int64
	Status      string
	From        *time.Time
	To          *time.Time
	Q           string
}

// ARAPFilter holds validated bill-list options.
type ARAPFilter struct {
	Family    string
	PartnerID int64
	From      *time.Time
	To        *time.Time
}

// AgingFilter holds validated aging options.
type AgingFilter struct {
	Family    string
	PartnerID int64
	AsOf      time.Time
}

// LedgerFilter holds validated account-ledger options.
type LedgerFilter struct {
	From *time.Time
	To   *time.Time
}

// Bill is one AR/AP bill with the partner payment term.
type Bill struct {
	ID          int64
	DocNo       string
	DocType     string
	DocDate     time.Time
	PartnerID   int64
	PartnerName string
	PaymentDays int
	TotalAmount decimal.Decimal
	PaidAmount  decimal.Decimal
	DebtAmount  decimal.Decimal
	OpenDebt    decimal.Decimal
	Status      string
	// Synthetic bills (courier fee) point back at the document that produced
	// them so the UI can open the source delivery.
	SourceDocID   int64
	SourceDocNo   string
	SourceDocType string
	// Latest approved receipt/payment touching the bill: bank serial and
	// voucher attachment count for quick reference.
	SerialNo     string
	VoucherCount int
}

// FinancePartnerRef is a display reference.
type FinancePartnerRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// FinanceAccountRef is a display reference.
type FinanceAccountRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AllocationDTO is one allocation in a payment detail.
type AllocationDTO struct {
	ID           string `json:"id"`
	BillID       string `json:"bill_id"`
	BillDocNo    string `json:"bill_doc_no"`
	BillDocType  string `json:"bill_doc_type"`
	BillDate     string `json:"bill_date"`
	BillTotal    string `json:"bill_total"`
	BillPaid     string `json:"bill_paid"`
	BillOpenDebt string `json:"bill_open_debt"`
	Amount       string `json:"amount"`
}

// PaymentSummaryDTO is the list payload.
type PaymentSummaryDTO struct {
	ID            string             `json:"id"`
	DocNo         string             `json:"doc_no"`
	PaymentType   string             `json:"payment_type"`
	Partner       *FinancePartnerRef `json:"partner"`
	Account       *FinanceAccountRef `json:"account"`
	TargetAccount *FinanceAccountRef `json:"target_account"`
	SourceDocID   *string            `json:"source_doc_id,omitempty"`
	SourceDocType string             `json:"source_doc_type,omitempty"`
	Amount        string             `json:"amount"`
	DocDate       string             `json:"doc_date"`
	Status        string             `json:"status"`
	Remark        string             `json:"remark"`
	SerialNo      string             `json:"serial_no,omitempty"`
	CreatedBy     string             `json:"created_by"`
	ApprovedBy    *string            `json:"approved_by"`
	ApprovedAt    *string            `json:"approved_at"`
	CreatedAt     string             `json:"created_at"`
	Version       int                `json:"version"`
}

// PaymentAttachmentDTO is one voucher shown on a payment detail.
type PaymentAttachmentDTO struct {
	ID          string `json:"id"`
	FileID      string `json:"file_id"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	SortOrder   int    `json:"sort_order"`
	URL         string `json:"url,omitempty"`
	ExpiresAt   string `json:"expires_at,omitempty"`
}

// CreditDTO is one return-credit application shown on a payment.
type CreditDTO struct {
	ID           string `json:"id"`
	ReturnBillID string `json:"return_bill_id"`
	ReturnDocNo  string `json:"return_doc_no"`
	TargetBillID string `json:"target_bill_id"`
	TargetDocNo  string `json:"target_doc_no"`
	Amount       string `json:"amount"`
}

// PaymentDTO is the detail/action payload.
type PaymentDTO struct {
	PaymentSummaryDTO
	Allocations []AllocationDTO        `json:"allocations,omitempty"`
	Credits     []CreditDTO            `json:"credits,omitempty"`
	Attachments []PaymentAttachmentDTO `json:"attachments,omitempty"`
}

// BillDTO is one AR/AP bill row.
type BillDTO struct {
	ID           string             `json:"id"`
	DocNo        string             `json:"doc_no"`
	DocType      string             `json:"doc_type"`
	DocDate      string             `json:"doc_date"`
	Partner      *FinancePartnerRef `json:"partner"`
	TotalAmount  string             `json:"total_amount"`
	PaidAmount   string             `json:"paid_amount"`
	OpenDebt     string             `json:"open_debt"`
	DueDate      string             `json:"due_date"`
	Status       string             `json:"status"`
	SourceDoc    *BillSourceRef     `json:"source_doc,omitempty"`
	SerialNo     string             `json:"serial_no,omitempty"`
	VoucherCount int                `json:"voucher_count"`
}

// BillSourceRef points a synthetic bill at its originating document.
type BillSourceRef struct {
	ID      string `json:"id"`
	DocNo   string `json:"doc_no"`
	DocType string `json:"doc_type"`
}

// ARAPTotalsDTO is the aggregate over the whole filtered bill set.
type ARAPTotalsDTO struct {
	TotalAmount string `json:"total_amount"`
	PaidAmount  string `json:"paid_amount"`
	OpenDebt    string `json:"open_debt"`
}

// ARAPPageDTO carries bill rows plus overall totals.
type ARAPPageDTO struct {
	Rows   []BillDTO     `json:"rows"`
	Totals ARAPTotalsDTO `json:"totals"`
}

// AgingBucketsDTO holds the four aging buckets in decimal strings.
type AgingBucketsDTO struct {
	Bucket0To30  string `json:"bucket_0_30"`
	Bucket31To60 string `json:"bucket_31_60"`
	Bucket61To90 string `json:"bucket_61_90"`
	BucketOver90 string `json:"bucket_over_90"`
	Total        string `json:"total"`
}

// PartnerAgingDTO is one partner's aging buckets.
type PartnerAgingDTO struct {
	Partner *FinancePartnerRef `json:"partner"`
	Buckets AgingBucketsDTO    `json:"buckets"`
}

// AgingResultDTO is the aging response.
type AgingResultDTO struct {
	AsOf     string            `json:"as_of"`
	Type     string            `json:"type"`
	Partners []PartnerAgingDTO `json:"partners"`
	Totals   AgingBucketsDTO   `json:"totals"`
}

// LedgerRow is one approved payment touching an account.
type LedgerRow struct {
	ID            int64
	DocNo         string
	PaymentType   string
	SourceKind    string // PAYMENT / ADJUSTMENT
	DocDate       time.Time
	PartnerID     int64
	PartnerName   string
	Direction     string // IN / OUT
	Amount        decimal.Decimal
	Remark        string
	BalanceBefore decimal.Decimal
	BalanceAfter  decimal.Decimal
}

// LedgerRowDTO is one approved payment row touching an account.
type LedgerRowDTO struct {
	ID            string             `json:"id"`
	DocNo         string             `json:"doc_no"`
	PaymentType   string             `json:"payment_type"`
	SourceKind    string             `json:"source_kind"` // PAYMENT / ADJUSTMENT
	DocDate       string             `json:"doc_date"`
	Partner       *FinancePartnerRef `json:"partner"`
	Direction     string             `json:"direction"` // IN / OUT
	Amount        string             `json:"amount"`
	SignedAmount  string             `json:"signed_amount"`
	BalanceBefore string             `json:"balance_before"`
	BalanceAfter  string             `json:"balance_after"`
	Remark        string             `json:"remark"`
}

// BillTotals is the overall amount aggregate of a filtered AR/AP set.
type BillTotals struct {
	Total decimal.Decimal
	Paid  decimal.Decimal
	Debt  decimal.Decimal
}

// Existing open bill used for allocation validation.
type OpenBill struct {
	ID         int64
	DocNo      string
	DocType    string
	PartnerID  int64
	Status     string
	PaidAmount decimal.Decimal
	DebtAmount decimal.Decimal
	OpenDebt   decimal.Decimal
}

// PartnerCatalog resolves partner type/enabled for receipts and payments.
type PartnerCatalog interface {
	GetPartner(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*masterdata.PartnerDTO, error)
}

// FamilyForDocType maps a bill document type to AR/AP.
func FamilyForDocType(docType string) string {
	switch docType {
	case DocSalesDelivery, DocSalesReturn, DocRetailSale:
		return FamilyAR
	case DocPurchaseReceipt, DocPurchaseReturn, DocCourierFee:
		return FamilyAP
	default:
		return ""
	}
}

// FamilyForPaymentType maps RECEIPT/PAYMENT to AR/AP.
func FamilyForPaymentType(paymentType string) string {
	switch paymentType {
	case TypeReceipt:
		return FamilyAR
	case TypePayment:
		return FamilyAP
	default:
		return ""
	}
}

// IsReturnDocType reports whether a document is a credit/return bill.
func IsReturnDocType(docType string) bool {
	switch docType {
	case DocSalesReturn, DocPurchaseReturn:
		return true
	default:
		return false
	}
}

// DocTypesForFamily returns the bill document types of a family.
func DocTypesForFamily(family string) []string {
	switch family {
	case FamilyAR:
		return []string{DocSalesDelivery, DocSalesReturn, DocRetailSale}
	case FamilyAP:
		return []string{DocPurchaseReceipt, DocPurchaseReturn, DocCourierFee}
	default:
		return nil
	}
}
