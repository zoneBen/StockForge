// Package inventory owns stock posting (moving average) and stock/ledger
// queries (docs/03 §10). Only this package writes inv_* tables.
package inventory

import (
	"time"

	"github.com/shopspring/decimal"
)

// Data-scope and field-policy resources.
const (
	ScopeStock   = "inventory.stock"
	ScopeLedger  = "inventory.ledger"
	PolicyStock  = "inventory.stock"
	PolicyLedger = "inventory.ledger"
)

// Balance is the mutable stock position for one (product, sku, warehouse).
type Balance struct {
	Quantity decimal.Decimal
	AvgCost  decimal.Decimal
}

// Movement is the result of applying one ledger line to a balance.
type Movement struct {
	Quantity          decimal.Decimal
	AvgCost           decimal.Decimal
	EffectiveUnitCost decimal.Decimal
	Amount            decimal.Decimal
}

// PostingDocument identifies the source document.
type PostingDocument struct {
	ID         int64
	DocNo      string
	DocType    string
	OccurredAt time.Time
}

// PostingLine is one base-unit quantity to post.
//
// SourceDocumentID/SourceLineID restrict a purchase return to the lots created
// by the original receipt. They are zero for every other document type.
type PostingLine struct {
	DocumentLineID int64
	ProductID      int64
	// ProductCode/ProductName/WarehouseName make stock errors readable.
	ProductCode      string
	ProductName      string
	WarehouseName    string
	SKUID            int64
	WarehouseID      int64
	BaseQuantity     decimal.Decimal
	UnitCost         decimal.Decimal
	ExplicitCost     bool
	BatchNo          string
	SourceDocumentID int64
	SourceLineID     int64
}

// PostingInput is one posting call. PostingID links every ledger row to the
// inv_stock_posting cycle that created it (0 for legacy/unlinked rows).
type PostingInput struct {
	TenantID  int64
	PostingID int64
	Document  PostingDocument
	Lines     []PostingLine
	Direction int // +1 inbound, -1 outbound
	BizType   string
	ActorID   int64
}

// TransferLine moves one base quantity from SourceWarehouseID to
// TargetWarehouseID. The inbound cost is the outbound moving-average cost
// captured in the same transaction (docs/03 §12.2).
type TransferLine struct {
	DocumentLineID    int64
	ProductID         int64
	SKUID             int64
	SourceWarehouseID int64
	TargetWarehouseID int64
	BaseQuantity      decimal.Decimal
	BatchNo           string
}

// AdjustmentLine records an absolute counted quantity for one stock key.
// PostAdjustmentTx converts CountedQuantity - on-hand into gain/loss rows.
type AdjustmentLine struct {
	DocumentLineID  int64
	ProductID       int64
	SKUID           int64
	WarehouseID     int64
	CountedQuantity decimal.Decimal
	BatchNo         string
}

// StockFilter is the validated stock query.
type StockFilter struct {
	ProductID   int64
	WarehouseID int64
	Q           string
}

// LedgerFilter is the validated ledger query. Direction 0 means both
// directions, +1 inbound only and -1 outbound only.
type LedgerFilter struct {
	ProductID   int64
	WarehouseID int64
	From        *time.Time
	To          *time.Time
	DocType     string
	Q           string
	Direction   int
}

// StockDTO is one stock balance row.
type StockDTO struct {
	ProductID     string  `json:"product_id"`
	ProductCode   string  `json:"product_code"`
	ProductName   string  `json:"product_name"`
	Spec          *string `json:"spec"`
	SKUID         string  `json:"sku_id"`
	SKUBarcode    *string `json:"sku_barcode"`
	WarehouseID   string  `json:"warehouse_id"`
	WarehouseCode string  `json:"warehouse_code"`
	WarehouseName string  `json:"warehouse_name"`
	UnitID        string  `json:"unit_id"`
	UnitName      string  `json:"unit_name"`
	Quantity      string  `json:"quantity"`
	AvgCost       string  `json:"avg_cost"`
	StockAmount   string  `json:"stock_amount"`
	UpdatedAt     string  `json:"updated_at"`
}

// LedgerDTO is one signed inventory ledger row.
type LedgerDTO struct {
	ID            string `json:"id"`
	OccurredAt    string `json:"occurred_at"`
	DocumentID    string `json:"document_id"`
	DocNo         string `json:"doc_no"`
	DocType       string `json:"doc_type"`
	ProductID     string `json:"product_id"`
	ProductCode   string `json:"product_code"`
	ProductName   string `json:"product_name"`
	SKUID         string `json:"sku_id"`
	WarehouseID   string `json:"warehouse_id"`
	WarehouseName string `json:"warehouse_name"`
	BizType       string `json:"biz_type"`
	Direction     int    `json:"direction"`
	Quantity      string `json:"quantity"`
	UnitCost      string `json:"unit_cost"`
	Amount        string `json:"amount"`
	BatchNo       string `json:"batch_no"`
}
