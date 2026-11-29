// Package purchasing implements the shared biz_document lifecycle for the
// purchasing, sales and inventory documents (docs/03 §5, §9, §10, §12).
//
// Despite the historical package name it owns every M2-A document type: the
// document-number prefix, partner/inventory rules and source-link validation
// are selected from doctypes.go.
package purchasing

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/modules/masterdata"
)

// Document types implemented by this service.
const (
	DocTypePurchaseReceipt = "PURCHASE_RECEIPT"
	DocTypePurchaseReturn  = "PURCHASE_RETURN"
	DocTypeSalesOrder      = "SALES_ORDER"
	DocTypeSalesDelivery   = "SALES_DELIVERY"
	DocTypeSalesReturn     = "SALES_RETURN"
	DocTypeTransfer        = "TRANSFER"
	DocTypeStocktakeEntry  = "STOCKTAKE_ENTRY"
	DocTypeStocktakeAdjust = "STOCKTAKE_ADJUST"
	DocTypeOtherIn         = "OTHER_IN"
	DocTypeOtherOut        = "OTHER_OUT"
	DocTypeRetailSale      = "RETAIL_SALE"
	DocTypeRetailReturn    = "RETAIL_RETURN"
)

// Retail payment methods persisted in biz_document.custom_fields.
const (
	PaymentCash   = "CASH"
	PaymentWechat = "WECHAT"
	PaymentAlipay = "ALIPAY"
	PaymentBank   = "BANK"
)

// PermCreditOverride allows approving a delivery that exceeds the customer's
// credit limit.
const PermCreditOverride = "sales.credit.override"

// PermHighValueApprove gates documents at or above the configured threshold.
const PermHighValueApprove = "approval.high_value.approve"

// PolicyResource is the field/data policy resource for purchase receipts. Use
// PolicyResourceFor for other types.
const PolicyResource = "purchasing.purchase_receipt"

// Document statuses.
const (
	StatusDraft     = "DRAFT"
	StatusSubmitted = "SUBMITTED"
	StatusApproved  = "APPROVED"
	StatusVoid      = "VOID"
)

// Fulfillment statuses for order-like documents.
const (
	FulfillmentNone     = "NONE"
	FulfillmentPartial  = "PARTIAL"
	FulfillmentComplete = "COMPLETE"
)

// Actions accepted by the state machine.
const (
	ActionSubmit    = "SUBMIT"
	ActionApprove   = "APPROVE"
	ActionUnapprove = "UNAPPROVE"
	ActionVoid      = "VOID"
)

// Document is the persisted header domain entity.
type Document struct {
	ID                int64
	TenantID          int64
	DocType           string
	DocNo             string
	DocDate           time.Time
	PartnerID         int64
	PartnerName       string
	WarehouseID       int64
	WarehouseName     string
	Status            string
	FulfillmentStatus string
	SourceDocID       int64
	SourceDocNo       string
	TotalQty          decimal.Decimal
	TotalAmount       decimal.Decimal
	Discount          decimal.Decimal
	Tax               decimal.Decimal
	PaidAmount        decimal.Decimal
	DebtAmount        decimal.Decimal
	PaymentMethod     string
	Remark            string
	CreatedBy         int64
	ApprovedBy        *int64
	ApprovedAt        *time.Time
	Version           int
	UpdatedAt         time.Time
}

// Line is the persisted document line with joined display fields.
type Line struct {
	ID                  int64
	LineNo              int
	ProductID           int64
	ProductCode         string
	ProductName         string
	Spec                string
	SKUID               int64
	UnitID              int64
	UnitName            string
	UnitDecimals        int
	BaseUnitDecimals    int
	Quantity            decimal.Decimal
	BaseQuantity        decimal.Decimal
	UnitPrice           decimal.Decimal
	Amount              decimal.Decimal
	WarehouseID         int64
	TargetWarehouseID   int64
	TargetWarehouseName string
	BatchNo             string
	Remark              string
	SourceLineID        int64
	FulfilledQuantity   decimal.Decimal
	ReturnedQuantity    decimal.Decimal
	CountedQuantity     *decimal.Decimal
}

// SourceLine is the locked subset of a source line needed for quantity
// validation and rollback.
type SourceLine struct {
	ID           int64
	ProductID    int64
	SKUID        int64
	UnitID       int64
	Quantity     decimal.Decimal
	BaseQuantity decimal.Decimal
	UnitPrice    decimal.Decimal
	Fulfilled    decimal.Decimal
	Returned     decimal.Decimal
}

// LineInput is the validated line supplied by the API.
type LineInput struct {
	ProductID         int64
	SKUID             int64
	UnitID            int64
	Quantity          decimal.Decimal
	UnitPrice         decimal.Decimal
	BatchNo           string
	Remark            string
	SourceLineID      int64
	TargetWarehouseID int64
	CountedQuantity   *decimal.Decimal
}

// DocumentInput is the use-case input for create/update.
type DocumentInput struct {
	DocType       string
	DocDate       time.Time
	PartnerID     int64
	WarehouseID   int64
	SourceDocID   int64
	PaymentMethod string
	Remark        string
	Version       int
	Lines         []LineInput
}

// ListFilter holds validated list query options.
type ListFilter struct {
	DocType     string
	Status      string
	PartnerID   int64
	WarehouseID int64
	From        *time.Time
	To          *time.Time
	Q           string
}

// PartnerRef and WarehouseRef are display references.
type PartnerRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type WarehouseRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// LineDTO is the client-facing line.
type LineDTO struct {
	ID                  string  `json:"id"`
	LineNo              int     `json:"line_no"`
	ProductID           string  `json:"product_id"`
	ProductCode         string  `json:"product_code"`
	ProductName         string  `json:"product_name"`
	Spec                *string `json:"spec"`
	SKUID               string  `json:"sku_id"`
	UnitID              string  `json:"unit_id"`
	UnitName            string  `json:"unit_name"`
	UnitDecimals        int     `json:"unit_decimals"`
	BaseUnitDecimals    int     `json:"base_unit_decimals"`
	Quantity            string  `json:"quantity"`
	BaseQuantity        string  `json:"base_quantity"`
	UnitPrice           string  `json:"unit_price"`
	Amount              string  `json:"amount"`
	WarehouseID         string  `json:"warehouse_id"`
	TargetWarehouseID   *string `json:"target_warehouse_id,omitempty"`
	TargetWarehouseName string  `json:"target_warehouse_name,omitempty"`
	BatchNo             string  `json:"batch_no"`
	Remark              string  `json:"remark"`
	SourceLineID        *string `json:"source_line_id,omitempty"`
	FulfilledQuantity   string  `json:"fulfilled_quantity"`
	ReturnedQuantity    string  `json:"returned_quantity"`
	CountedQuantity     *string `json:"counted_quantity,omitempty"`
}

// DocumentSummaryDTO is the list payload.
type DocumentSummaryDTO struct {
	ID                string        `json:"id"`
	DocNo             string        `json:"doc_no"`
	DocType           string        `json:"doc_type"`
	DocDate           string        `json:"doc_date"`
	Partner           *PartnerRef   `json:"partner"`
	Warehouse         *WarehouseRef `json:"warehouse"`
	Status            string        `json:"status"`
	FulfillmentStatus string        `json:"fulfillment_status"`
	SourceDocID       *string       `json:"source_doc_id,omitempty"`
	SourceDocNo       string        `json:"source_doc_no,omitempty"`
	Version           int           `json:"version"`
	TotalQty          string        `json:"total_qty"`
	TotalAmount       string        `json:"total_amount"`
	DiscountAmount    string        `json:"discount_amount"`
	TaxAmount         string        `json:"tax_amount"`
	PaidAmount        string        `json:"paid_amount"`
	DebtAmount        string        `json:"debt_amount"`
	PaymentMethod     string        `json:"payment_method,omitempty"`
	Remark            string        `json:"remark"`
	CreatedBy         string        `json:"created_by"`
	UpdatedAt         string        `json:"updated_at"`
}

// DocumentDTO is the full detail/action payload.
type DocumentDTO struct {
	DocumentSummaryDTO
	ApprovedBy *string   `json:"approved_by"`
	ApprovedAt *string   `json:"approved_at"`
	Lines      []LineDTO `json:"lines"`
	Warnings   []string  `json:"warnings,omitempty"`
}

// Catalog is the master-data port used to validate and resolve references.
type Catalog interface {
	GetProduct(ctx context.Context, tenantID, id int64) (*masterdata.ProductDTO, error)
	GetPartner(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*masterdata.PartnerDTO, error)
	GetWarehouse(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*masterdata.WarehouseDTO, error)
}
