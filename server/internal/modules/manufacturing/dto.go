package manufacturing

import (
	"github.com/shopspring/decimal"
	"stockforge/server/internal/core/dec"
)

// BOMSummaryDTO is the list payload.
type BOMSummaryDTO struct {
	ID             string  `json:"id"`
	ProductID      string  `json:"product_id"`
	ProductCode    string  `json:"product_code"`
	ProductName    string  `json:"product_name"`
	ProductType    string  `json:"product_type"`
	Version        string  `json:"version"`
	Name           string  `json:"name"`
	BaseQty        string  `json:"base_qty"`
	Status         string  `json:"status"`
	EffectiveFrom  *string `json:"effective_from"`
	EffectiveTo    *string `json:"effective_to"`
	LineCount      int     `json:"line_count"`
	OperationCount int     `json:"operation_count"`
	UpdatedAt      string  `json:"updated_at"`
	VersionNo      int     `json:"version_no"`
}

// BOMLineDTO is one component line.
type BOMLineDTO struct {
	ID            string  `json:"id"`
	LineNo        int     `json:"line_no"`
	ProductID     string  `json:"product_id"`
	ProductCode   string  `json:"product_code"`
	ProductName   string  `json:"product_name"`
	Spec          *string `json:"spec"`
	SKUID         string  `json:"sku_id"`
	UnitID        string  `json:"unit_id"`
	UnitName      string  `json:"unit_name"`
	QtyPer        string  `json:"qty_per"`
	ScrapRate     string  `json:"scrap_rate"`
	IsOptional    bool    `json:"is_optional"`
	SubstituteGrp string  `json:"substitute_group,omitempty"`
	Remark        string  `json:"remark"`
}

// BOMOperationDTO is one operation line.
type BOMOperationDTO struct {
	ID            string `json:"id"`
	SeqNo         int    `json:"seq_no"`
	OperationType string `json:"operation_type"`
	Name          string `json:"name"`
	WorkCenter    string `json:"work_center"`
	SetupMinutes  string `json:"setup_minutes"`
	RunMinutes    string `json:"run_minutes"`
	CostMode      string `json:"cost_mode"`
	CostRate      string `json:"cost_rate"`
	Remark        string `json:"remark"`
}

// BOMDTO is the detail payload.
type BOMDTO struct {
	BOMSummaryDTO
	Remark     string            `json:"remark"`
	Lines      []BOMLineDTO      `json:"lines"`
	Operations []BOMOperationDTO `json:"operations"`
	CanEdit    bool              `json:"can_edit"`
}

// ReverseUsageDTO is one active BOM that consumes a component.
type ReverseUsageDTO struct {
	BOMID       string `json:"bom_id"`
	ProductID   string `json:"product_id"`
	ProductCode string `json:"product_code"`
	ProductName string `json:"product_name"`
	Version     string `json:"version"`
	QtyPer      string `json:"qty_per"`
	ScrapRate   string `json:"scrap_rate"`
	BaseQty     string `json:"base_qty"`
}

// WorkOrderSummaryDTO is the list payload.
type WorkOrderSummaryDTO struct {
	ID           string  `json:"id"`
	DocNo        string  `json:"doc_no"`
	ProductID    string  `json:"product_id"`
	ProductCode  string  `json:"product_code"`
	ProductName  string  `json:"product_name"`
	Spec         *string `json:"spec"`
	BOMID        *string `json:"bom_id"`
	BOMVersion   string  `json:"bom_version,omitempty"`
	SourceDocID  *string `json:"source_doc_id,omitempty"`
	SourceDocNo  string  `json:"source_doc_no,omitempty"`
	PartnerID    *string `json:"partner_id,omitempty"`
	PartnerName  string  `json:"partner_name,omitempty"`
	PlannedQty   string  `json:"planned_qty"`
	CompletedQty string  `json:"completed_qty"`
	Status       string  `json:"status"`
	PlannedStart *string `json:"planned_start"`
	PlannedEnd   *string `json:"planned_end"`
	ActualStart  *string `json:"actual_start"`
	ActualEnd    *string `json:"actual_end"`
	UpdatedAt    string  `json:"updated_at"`
	Version      int     `json:"version"`
}

// WorkOrderMaterialDTO is one snapshotted component requirement.
type WorkOrderMaterialDTO struct {
	ID           string  `json:"id"`
	LineNo       int     `json:"line_no"`
	ProductID    string  `json:"product_id"`
	ProductCode  string  `json:"product_code"`
	ProductName  string  `json:"product_name"`
	Spec         *string `json:"spec"`
	SKUID        string  `json:"sku_id"`
	UnitID       string  `json:"unit_id"`
	UnitName     string  `json:"unit_name"`
	RequiredQty  string  `json:"required_qty"`
	IssuedQty    string  `json:"issued_qty"`
	RemainingQty string  `json:"remaining_qty"`
	IssuedAmount string  `json:"issued_amount"`
	WarehouseID  string  `json:"warehouse_id"`
	Remark       string  `json:"remark"`
}

// WorkOrderOperationDTO is one reported operation.
type WorkOrderOperationDTO struct {
	ID            string  `json:"id"`
	SeqNo         int     `json:"seq_no"`
	OperationType string  `json:"operation_type"`
	Name          string  `json:"name"`
	WorkCenter    string  `json:"work_center"`
	Status        string  `json:"status"`
	OperatorID    *string `json:"operator_id,omitempty"`
	StartedAt     *string `json:"started_at,omitempty"`
	FinishedAt    *string `json:"finished_at,omitempty"`
	GoodQty       string  `json:"good_qty"`
	ScrapQty      string  `json:"scrap_qty"`
	SetupMinutes  string  `json:"setup_minutes"`
	RunMinutes    string  `json:"run_minutes"`
	CostMode      string  `json:"cost_mode"`
	CostRate      string  `json:"cost_rate"`
	Cost          string  `json:"cost"`
	CustomFields  any     `json:"custom_fields,omitempty"`
	Remark        string  `json:"remark"`
}

// WorkOrderCostDTO summarizes the cost collected so far.
type WorkOrderCostDTO struct {
	MaterialCost  string `json:"material_cost"`
	OperationCost string `json:"operation_cost"`
	TotalCost     string `json:"total_cost"`
	CompletedQty  string `json:"completed_qty"`
	UnitCost      string `json:"unit_cost"`
	PlannedQty    string `json:"planned_qty"`
}

// ProductionDocDTO is one issue/return/receipt document linked to a work order.
type ProductionDocDTO struct {
	ID          string `json:"id"`
	DocType     string `json:"doc_type"`
	DocTypeName string `json:"doc_type_name"`
	DocNo       string `json:"doc_no"`
	DocDate     string `json:"doc_date"`
	TotalQty    string `json:"total_qty"`
}

// WorkOrderDTO is the detail payload.
type WorkOrderDTO struct {
	WorkOrderSummaryDTO
	CustomFields   map[string]any          `json:"custom_fields,omitempty"`
	Remark         string                  `json:"remark"`
	Materials      []WorkOrderMaterialDTO  `json:"materials"`
	Operations     []WorkOrderOperationDTO `json:"operations"`
	Cost           WorkOrderCostDTO        `json:"cost"`
	ProductionDocs []ProductionDocDTO      `json:"production_docs"`
	IssueDocID     *string                 `json:"issue_doc_id,omitempty"`
	ReturnDocID    *string                 `json:"return_doc_id,omitempty"`
	ReceiptDocID   *string                 `json:"receipt_doc_id,omitempty"`
}

func toBOMSummaryDTO(b BOM) BOMSummaryDTO {
	lineCount := b.LineCount
	if lineCount == 0 {
		lineCount = len(b.Lines)
	}
	operationCount := b.OperationCount
	if operationCount == 0 {
		operationCount = len(b.Operations)
	}
	return BOMSummaryDTO{
		ID:             idString(b.ID),
		ProductID:      idString(b.ProductID),
		ProductCode:    b.ProductCode,
		ProductName:    b.ProductName,
		ProductType:    b.ProductType,
		Version:        b.Version,
		Name:           b.Name,
		BaseQty:        dec.FormatQty(b.BaseQty),
		Status:         b.Status,
		EffectiveFrom:  dateString(b.EffectiveFrom),
		EffectiveTo:    dateString(b.EffectiveTo),
		LineCount:      lineCount,
		OperationCount: operationCount,
		UpdatedAt:      timeString(b.UpdatedAt),
		VersionNo:      b.VersionNo,
	}
}

func toBOMDTO(b BOM) BOMDTO {
	lines := make([]BOMLineDTO, 0, len(b.Lines))
	for _, line := range b.Lines {
		lines = append(lines, BOMLineDTO{
			ID: idString(line.ID), LineNo: line.LineNo,
			ProductID: idString(line.ProductID), ProductCode: line.ProductCode,
			ProductName: line.ProductName, Spec: specPtr(line.Spec),
			SKUID: idString(line.SKUID), UnitID: idString(line.UnitID), UnitName: line.UnitName,
			QtyPer: dec.FormatQty(line.QtyPer), ScrapRate: dec.Format(line.ScrapRate, 4),
			IsOptional: line.IsOptional, SubstituteGrp: line.SubstituteGrp, Remark: line.Remark,
		})
	}
	ops := make([]BOMOperationDTO, 0, len(b.Operations))
	for _, op := range b.Operations {
		ops = append(ops, BOMOperationDTO{
			ID: idString(op.ID), SeqNo: op.SeqNo, OperationType: op.OperationType,
			Name: op.Name, WorkCenter: op.WorkCenter,
			SetupMinutes: dec.FormatQty(op.SetupMinutes), RunMinutes: dec.FormatQty(op.RunMinutes),
			CostMode: op.CostMode, CostRate: dec.FormatCost(op.CostRate), Remark: op.Remark,
		})
	}
	return BOMDTO{
		BOMSummaryDTO: toBOMSummaryDTO(b),
		Remark:        b.Remark,
		Lines:         lines,
		Operations:    ops,
		CanEdit:       b.Status == BOMStatusDraft,
	}
}

func toWorkOrderSummaryDTO(w WorkOrder) WorkOrderSummaryDTO {
	return WorkOrderSummaryDTO{
		ID: idString(w.ID), DocNo: w.DocNo,
		ProductID: idString(w.ProductID), ProductCode: w.ProductCode,
		ProductName: w.ProductName, Spec: specPtr(w.Spec),
		BOMID: optionalID(w.BOMID), BOMVersion: w.BOMVersion,
		SourceDocID: optionalID(w.SourceDocID), SourceDocNo: w.SourceDocNo,
		PartnerID: optionalID(w.PartnerID), PartnerName: w.PartnerName,
		PlannedQty: dec.FormatQty(w.PlannedQty), CompletedQty: dec.FormatQty(w.CompletedQty),
		Status:       w.Status,
		PlannedStart: dateString(w.PlannedStart), PlannedEnd: dateString(w.PlannedEnd),
		ActualStart: timePtrString(w.ActualStart), ActualEnd: timePtrString(w.ActualEnd),
		UpdatedAt: timeString(w.UpdatedAt), Version: w.Version,
	}
}

func toWorkOrderDTO(w WorkOrder) WorkOrderDTO {
	materials := make([]WorkOrderMaterialDTO, 0, len(w.Materials))
	for _, m := range w.Materials {
		materials = append(materials, WorkOrderMaterialDTO{
			ID: idString(m.ID), LineNo: m.LineNo,
			ProductID: idString(m.ProductID), ProductCode: m.ProductCode,
			ProductName: m.ProductName, Spec: specPtr(m.Spec),
			SKUID: idString(m.SKUID), UnitID: idString(m.UnitID), UnitName: m.UnitName,
			RequiredQty: dec.FormatQty(m.RequiredQty), IssuedQty: dec.FormatQty(m.IssuedQty),
			RemainingQty: dec.FormatQty(m.RemainingQty()),
			IssuedAmount: dec.FormatAmount(m.IssuedAmount),
			WarehouseID:  idString(m.WarehouseID), Remark: m.Remark,
		})
	}
	ops := make([]WorkOrderOperationDTO, 0, len(w.Operations))
	for _, op := range w.Operations {
		ops = append(ops, WorkOrderOperationDTO{
			ID: idString(op.ID), SeqNo: op.SeqNo, OperationType: op.OperationType,
			Name: op.Name, WorkCenter: op.WorkCenter, Status: op.Status,
			OperatorID: optionalID(op.OperatorID),
			StartedAt:  timePtrString(op.StartedAt), FinishedAt: timePtrString(op.FinishedAt),
			GoodQty: dec.FormatQty(op.GoodQty), ScrapQty: dec.FormatQty(op.ScrapQty),
			SetupMinutes: dec.FormatQty(op.SetupMinutes), RunMinutes: dec.FormatQty(op.RunMinutes),
			CostMode: op.CostMode, CostRate: dec.FormatCost(op.CostRate),
			Cost: dec.FormatAmount(op.Cost), CustomFields: op.CustomFields, Remark: op.Remark,
		})
	}
	materialCost := decimal.Zero
	for _, m := range w.Materials {
		materialCost = materialCost.Add(m.IssuedAmount)
	}
	operationCost := decimal.Zero
	for _, op := range w.Operations {
		operationCost = operationCost.Add(op.Cost)
	}
	total := materialCost.Add(operationCost)
	baseQty := w.CompletedQty
	if !baseQty.IsPositive() {
		baseQty = w.PlannedQty
	}
	unitCost := decimal.Zero
	if baseQty.IsPositive() {
		unitCost = total.DivRound(baseQty, 4)
	}
	return WorkOrderDTO{
		WorkOrderSummaryDTO: toWorkOrderSummaryDTO(w),
		CustomFields:        w.CustomFields,
		Remark:              w.Remark,
		Materials:           materials,
		Operations:          ops,
		Cost: WorkOrderCostDTO{
			MaterialCost: dec.FormatAmount(materialCost), OperationCost: dec.FormatAmount(operationCost),
			TotalCost: dec.FormatAmount(total), CompletedQty: dec.FormatQty(w.CompletedQty),
			PlannedQty: dec.FormatQty(w.PlannedQty), UnitCost: dec.FormatCost(unitCost),
		},
		IssueDocID: optionalID(w.IssueDocID), ReturnDocID: optionalID(w.ReturnDocID),
		ReceiptDocID: optionalID(w.ReceiptDocID),
	}
}

// BOMNodeDTO is one node in a multi-level BOM explosion.
type BOMNodeDTO struct {
	Level       int     `json:"level"`
	ParentCode  string  `json:"parent_code"`
	ProductID   string  `json:"product_id"`
	ProductCode string  `json:"product_code"`
	ProductName string  `json:"product_name"`
	Spec        *string `json:"spec"`
	SKUID       string  `json:"sku_id"`
	UnitName    string  `json:"unit_name"`
	BOMID       *string `json:"bom_id"`
	BOMVersion  string  `json:"bom_version,omitempty"`
	QtyPer      string  `json:"qty_per"`
	ScrapRate   string  `json:"scrap_rate"`
	RequiredQty string  `json:"required_qty"`
	HasBOM      bool    `json:"has_bom"`
}

// BOMRequirementDTO is an aggregated leaf material requirement.
type BOMRequirementDTO struct {
	ProductID   string  `json:"product_id"`
	ProductCode string  `json:"product_code"`
	ProductName string  `json:"product_name"`
	Spec        *string `json:"spec"`
	SKUID       string  `json:"sku_id"`
	UnitName    string  `json:"unit_name"`
	RequiredQty string  `json:"required_qty"`
	UnitCost    *string `json:"unit_cost,omitempty"`
	Amount      *string `json:"amount,omitempty"`
}

// BOMExplosionDTO is the multi-level explosion result.
type BOMExplosionDTO struct {
	BOMID             string              `json:"bom_id"`
	ProductID         string              `json:"product_id"`
	Version           string              `json:"version"`
	Quantity          string              `json:"quantity"`
	BaseQty           string              `json:"base_qty"`
	MaxDepth          int                 `json:"max_depth"`
	Tree              []BOMNodeDTO        `json:"tree"`
	Requirements      []BOMRequirementDTO `json:"requirements"`
	TotalMaterialCost *string             `json:"total_material_cost,omitempty"`
	Warnings          []string            `json:"warnings,omitempty"`
}
