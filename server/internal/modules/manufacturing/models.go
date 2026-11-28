// Package manufacturing implements BOMs, work orders and light production
// (docs/06, docs/03 §7). Production issue/return/receipt movements post through
// the shared inventory posting service inside the same transaction.
package manufacturing

import (
	"time"

	"github.com/shopspring/decimal"
)

// BOM statuses.
const (
	BOMStatusDraft    = "DRAFT"
	BOMStatusActive   = "ACTIVE"
	BOMStatusInactive = "INACTIVE"
)

// Work order statuses.
const (
	WOStatusDraft      = "DRAFT"
	WOStatusReleased   = "RELEASED"
	WOStatusInProgress = "IN_PROGRESS"
	WOStatusCompleted  = "COMPLETED"
	WOStatusClosed     = "CLOSED"
)

// Work order operation statuses.
const (
	OpStatusPending = "PENDING"
	OpStatusRunning = "RUNNING"
	OpStatusDone    = "DONE"
)

// Operation types.
const (
	OpTypeAssembly = "ASSEMBLY"
	OpTypeLaser    = "LASER"
	OpTypePacking  = "PACKING"
	OpTypeQC       = "QC"
	OpTypeOther    = "OTHER"
)

// Operation cost modes.
const (
	CostModeTime  = "TIME"  // setup + run_minutes * qty, rate per minute
	CostModePiece = "PIECE" // good_qty * rate
	CostModeFixed = "FIXED" // fixed rate per work order
)

// Production document types written into biz_document.
const (
	DocTypeProductionIssue   = "PRODUCTION_ISSUE"
	DocTypeProductionReturn  = "PRODUCTION_RETURN"
	DocTypeProductionReceipt = "PRODUCTION_RECEIPT"
)

// Document prefixes.
const (
	prefixBOM     = "BOM"
	prefixWO      = "GD"
	prefixIssue   = "GDL"
	prefixReturn  = "GTL"
	prefixReceipt = "GCR"
)

// BOM is the persisted BOM header with its lines and operations.
type BOM struct {
	ID             int64
	TenantID       int64
	ProductID      int64
	ProductCode    string
	ProductName    string
	ProductType    string
	Version        string
	Name           string
	BaseQty        decimal.Decimal
	Status         string
	EffectiveFrom  *time.Time
	EffectiveTo    *time.Time
	Remark         string
	CreatedBy      int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
	VersionNo      int
	LineCount      int
	OperationCount int
	Lines          []BOMLine
	Operations     []BOMOperation
}

// BOMLine is one component requirement.
type BOMLine struct {
	ID            int64
	TenantID      int64
	BOMID         int64
	LineNo        int
	ProductID     int64
	ProductCode   string
	ProductName   string
	Spec          string
	SKUID         int64
	UnitID        int64
	UnitName      string
	QtyPer        decimal.Decimal
	ScrapRate     decimal.Decimal
	IsOptional    bool
	SubstituteGrp string
	Remark        string
	PurchasePrice decimal.Decimal
	AvgCost       decimal.Decimal
}

// BOMOperation is one manufacturing step.
type BOMOperation struct {
	ID            int64
	TenantID      int64
	BOMID         int64
	SeqNo         int
	OperationType string
	Name          string
	WorkCenter    string
	SetupMinutes  decimal.Decimal
	RunMinutes    decimal.Decimal
	CostMode      string
	CostRate      decimal.Decimal
	Remark        string
}

// WorkOrder is the persisted work-order header with snapshotted materials and
// operations.
type WorkOrder struct {
	ID           int64
	TenantID     int64
	DocNo        string
	ProductID    int64
	ProductCode  string
	ProductName  string
	Spec         string
	SKUID        int64
	UnitID       int64
	UnitName     string
	BOMID        int64
	BOMVersion   string
	SourceDocID  int64
	SourceDocNo  string
	PartnerID    int64
	PartnerName  string
	PlannedQty   decimal.Decimal
	CompletedQty decimal.Decimal
	CostPosted   decimal.Decimal
	Status       string
	PlannedStart *time.Time
	PlannedEnd   *time.Time
	ActualStart  *time.Time
	ActualEnd    *time.Time
	CustomFields map[string]any
	Remark       string
	IssueDocID   int64
	ReturnDocID  int64
	ReceiptDocID int64
	CreatedBy    int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Version      int
	Materials    []WorkOrderMaterial
	Operations   []WorkOrderOperation
}

// WorkOrderMaterial is a snapshotted component requirement.
type WorkOrderMaterial struct {
	ID           int64
	TenantID     int64
	WorkOrderID  int64
	BOMLineID    int64
	LineNo       int
	ProductID    int64
	ProductCode  string
	ProductName  string
	Spec         string
	SKUID        int64
	UnitID       int64
	UnitName     string
	RequiredQty  decimal.Decimal
	IssuedQty    decimal.Decimal
	IssuedAmount decimal.Decimal
	WarehouseID  int64
	Remark       string
	AvailableQty decimal.Decimal
}

// RemainingQty is the quantity still allowed to be issued.
func (m WorkOrderMaterial) RemainingQty() decimal.Decimal {
	remaining := m.RequiredQty.Sub(m.IssuedQty)
	if remaining.IsNegative() {
		return decimal.Zero
	}
	return remaining
}

// WorkOrderOperation is a snapshotted operation with accumulated reporting.
type WorkOrderOperation struct {
	ID            int64
	TenantID      int64
	WorkOrderID   int64
	SeqNo         int
	OperationType string
	Name          string
	WorkCenter    string
	Status        string
	OperatorID    int64
	StartedAt     *time.Time
	FinishedAt    *time.Time
	GoodQty       decimal.Decimal
	ScrapQty      decimal.Decimal
	SetupMinutes  decimal.Decimal
	RunMinutes    decimal.Decimal
	CostMode      string
	CostRate      decimal.Decimal
	SetupCharged  bool
	Cost          decimal.Decimal
	CustomFields  map[string]any
	Remark        string
}

// BOMLineInput is one component on create/update.
type BOMLineInput struct {
	ProductID     int64
	SKUID         int64
	UnitID        int64
	QtyPer        decimal.Decimal
	ScrapRate     decimal.Decimal
	IsOptional    bool
	SubstituteGrp string
	Remark        string
}

// BOMOperationInput is one operation on create/update.
type BOMOperationInput struct {
	SeqNo         int
	OperationType string
	Name          string
	WorkCenter    string
	SetupMinutes  decimal.Decimal
	RunMinutes    decimal.Decimal
	CostMode      string
	CostRate      decimal.Decimal
	Remark        string
}

// BOMInput creates or replaces a draft BOM.
type BOMInput struct {
	ProductID     int64
	Version       string
	Name          string
	BaseQty       decimal.Decimal
	Status        string
	EffectiveFrom *time.Time
	EffectiveTo   *time.Time
	Remark        string
	Lines         []BOMLineInput
	Operations    []BOMOperationInput
	VersionNo     int
}

// BOMListFilter holds BOM list query options.
type BOMListFilter struct {
	ProductID   int64
	Status      string
	Q           string
	ComponentID int64
}

// CostModeSetting is the material costing basis for BOM simulation.
const (
	CostBasisAverage  = "AVERAGE"
	CostBasisPurchase = "PURCHASE"
)

// CostSimulationInput asks for a BOM cost at a given quantity.
type CostSimulationInput struct {
	Quantity int64
	Basis    string
}

// CostLineDTO is one simulated material or operation cost.
type CostLineDTO struct {
	Kind         string `json:"kind"` // MATERIAL / OPERATION
	Name         string `json:"name"`
	Code         string `json:"code,omitempty"`
	Quantity     string `json:"quantity"`
	UnitCost     string `json:"unit_cost"`
	ScrapRate    string `json:"scrap_rate,omitempty"`
	Amount       string `json:"amount"`
	CostMode     string `json:"cost_mode,omitempty"`
	SetupMinutes string `json:"setup_minutes,omitempty"`
	RunMinutes   string `json:"run_minutes,omitempty"`
}

// CostSimulationDTO is the BOM cost result (read-only, never posts stock).
type CostSimulationDTO struct {
	BOMID         string        `json:"bom_id"`
	ProductID     string        `json:"product_id"`
	Version       string        `json:"version"`
	Quantity      string        `json:"quantity"`
	BaseQty       string        `json:"base_qty"`
	Basis         string        `json:"basis"`
	MaterialCost  string        `json:"material_cost"`
	OperationCost string        `json:"operation_cost"`
	TotalCost     string        `json:"total_cost"`
	UnitCost      string        `json:"unit_cost"`
	Lines         []CostLineDTO `json:"lines"`
	Warnings      []string      `json:"warnings,omitempty"`
}

// WorkOrderInput creates a work order from a BOM (manual or sales order).
type WorkOrderInput struct {
	ProductID    int64
	BOMID        int64
	WarehouseID  int64
	PartnerID    int64
	PlannedQty   decimal.Decimal
	PlannedStart *time.Time
	PlannedEnd   *time.Time
	CustomFields map[string]any
	Remark       string
	SourceDocID  int64
}

// WorkOrderUpdate patches the editable header of a draft work order.
type WorkOrderUpdate struct {
	PlannedQty   *decimal.Decimal
	PlannedStart *time.Time
	PlannedEnd   *time.Time
	CustomFields map[string]any
	Remark       *string
	Version      int
}

// WorkOrderListFilter holds list query options.
type WorkOrderListFilter struct {
	Status    string
	ProductID int64
	SourceID  int64
	Q         string
	From      *time.Time
	To        *time.Time
}

// IssueLineInput is one component issue/return.
type IssueLineInput struct {
	MaterialID int64
	Quantity   decimal.Decimal
	BatchNo    string
}

// MaterialMovementInput posts components out (issue) or back in (return).
type MaterialMovementInput struct {
	WarehouseID int64
	OccurredAt  time.Time
	Lines       []IssueLineInput
	Remark      string
}

// ReportInput records one operation report.
type ReportInput struct {
	OperationID  int64
	GoodQty      decimal.Decimal
	ScrapQty     decimal.Decimal
	OperatorID   int64
	StartedAt    *time.Time
	FinishedAt   *time.Time
	CustomFields map[string]any
	Remark       string
}

// CompletionInput posts finished goods into stock.
type CompletionInput struct {
	Quantity    decimal.Decimal
	WarehouseID int64
	BatchNo     string
	OccurredAt  time.Time
	Remark      string
}

// ShortageRowDTO is one aggregate component gap.
type ShortageRowDTO struct {
	ProductID      string  `json:"product_id"`
	ProductCode    string  `json:"product_code"`
	ProductName    string  `json:"product_name"`
	Spec           *string `json:"spec"`
	SKUID          string  `json:"sku_id"`
	WarehouseID    string  `json:"warehouse_id"`
	WarehouseName  string  `json:"warehouse_name"`
	RequiredQty    string  `json:"required_qty"`
	IssuedQty      string  `json:"issued_qty"`
	AvailableQty   string  `json:"available_qty"`
	ShortageQty    string  `json:"shortage_qty"`
	WorkOrderCount int     `json:"work_order_count"`
}
