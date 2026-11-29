package inventory

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/policy"
	"stockforge/server/internal/core/scope"
)

const (
	maxSourcesPerLine = 200
	defaultTraceDepth = 3
	defaultMaxNodes   = 200
	maxTraceDepth     = 5
	maxTraceNodes     = 500
)

// DocumentAccess authorizes viewing one document type in one warehouse. The
// callback is injected by the application layer so inventory never imports
// purchasing or manufacturing.
type DocumentAccess func(caps *authx.Capabilities, docType string, warehouseID int64) bool

// SetDocumentAccess installs the document authorization callback.
func (s *Service) SetDocumentAccess(fn DocumentAccess) { s.documentAccess = fn }

// TraceOptions are the validated trace query limits.
type TraceOptions struct {
	Depth    int
	MaxNodes int
}

// TraceDTO is one document's inventory source/consumer lineage.
type TraceDTO struct {
	Document  TraceDocumentDTO `json:"document"`
	Lines     []TraceLineDTO   `json:"lines"`
	Truncated bool             `json:"truncated"`
	NodeCount int              `json:"node_count"`
}

// TraceDocumentDTO is the traced document header.
type TraceDocumentDTO struct {
	ID            string `json:"id"`
	DocNo         string `json:"doc_no"`
	DocType       string `json:"doc_type"`
	DocDate       string `json:"doc_date"`
	Status        string `json:"status"`
	WarehouseID   string `json:"warehouse_id"`
	WarehouseName string `json:"warehouse_name"`
	Direction     string `json:"direction"`
}

// TraceDocRefDTO is a short reference to a related document.
type TraceDocRefDTO struct {
	ID      string `json:"id"`
	DocNo   string `json:"doc_no"`
	DocType string `json:"doc_type"`
	DocDate string `json:"doc_date"`
}

// TraceLineDTO is one traced document line.
type TraceLineDTO struct {
	LineID         string               `json:"line_id"`
	LineNo         int                  `json:"line_no"`
	ProductID      string               `json:"product_id"`
	ProductCode    string               `json:"product_code"`
	ProductName    string               `json:"product_name"`
	SKUID          string               `json:"sku_id"`
	UnitName       string               `json:"unit_name"`
	Quantity       string               `json:"quantity"`
	BatchNo        string               `json:"batch_no"`
	Direction      string               `json:"direction"`
	HasSourceData  bool                 `json:"has_source_data"`
	NoSourceReason string               `json:"no_source_reason"`
	Sources        []TraceSourceDTO     `json:"sources"`
	ConsumedBy     []TraceConsumedByDTO `json:"consumed_by"`
}

// TraceSourceDTO is one lot consumed by a line, optionally with its own
// upstream chain.
type TraceSourceDTO struct {
	LotID      string           `json:"lot_id"`
	Quantity   string           `json:"quantity"`
	BatchNo    string           `json:"batch_no"`
	UnitCost   *string          `json:"unit_cost,omitempty"`
	Amount     *string          `json:"amount,omitempty"`
	OriginType string           `json:"origin_type"`
	Document   *TraceDocRefDTO  `json:"document,omitempty"`
	LineID     string           `json:"line_id,omitempty"`
	Upstream   []TraceSourceDTO `json:"upstream"`
	Depth      int              `json:"depth"`
}

// TraceConsumedByDTO is one outbound document that consumed a traced inbound
// lot.
type TraceConsumedByDTO struct {
	Document *TraceDocRefDTO `json:"document,omitempty"`
	LineID   string          `json:"line_id"`
	Quantity string          `json:"quantity"`
	Amount   *string         `json:"amount,omitempty"`
	Date     string          `json:"date"`
}

// traceRun carries the limits and authorizations of one trace request.
type traceRun struct {
	svc          *Service
	ctx          context.Context
	tenantID     int64
	caps         *authx.Capabilities
	depth        int
	maxNodes     int
	warehouseIDs []string
	restricted   bool
	maskUnitCost bool
	maskAmount   bool
	truncated    bool
	nodes        int
}

// traceSourceNode is the internal representation of a source lot while the
// upstream chain is expanded.
type traceSourceNode struct {
	LotID            int64
	Quantity         decimal.Decimal
	BatchNo          string
	UnitCost         decimal.Decimal
	Amount           *decimal.Decimal
	OriginType       string
	OriginLotID      int64
	InDocumentLineID int64
	Doc              *traceDocRow
}

// Trace returns the inventory lineage of one document.
func (s *Service) Trace(ctx context.Context, tenantID int64, caps *authx.Capabilities, documentID int64, opts TraceOptions) (*TraceDTO, error) {
	if s == nil || s.store == nil {
		return nil, apperr.Internal("inventory service is not configured")
	}
	if documentID <= 0 {
		return nil, apperr.Validation("document_id is invalid")
	}
	if opts.Depth == 0 {
		opts.Depth = defaultTraceDepth
	}
	if opts.Depth < 1 || opts.Depth > maxTraceDepth {
		return nil, apperr.Validation("depth must be between 1 and 5")
	}
	if opts.MaxNodes == 0 {
		opts.MaxNodes = defaultMaxNodes
	}
	if opts.MaxNodes < 1 || opts.MaxNodes > maxTraceNodes {
		return nil, apperr.Validation("max_nodes must be between 1 and 500")
	}

	doc, err := s.store.TraceDocument(ctx, tenantID, documentID)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	if doc == nil {
		return nil, apperr.NotFound("document not found")
	}
	if !s.canViewDocument(caps, doc) {
		return nil, apperr.NotFound("document not found")
	}

	warehouseIDs, restricted := scope.WarehouseIDs(caps, ScopeStock, ScopeLedger)
	run := &traceRun{
		svc: s, ctx: ctx, tenantID: tenantID, caps: caps,
		depth: opts.Depth, maxNodes: opts.MaxNodes,
		warehouseIDs: warehouseIDs, restricted: restricted,
		maskUnitCost: fieldMasked(caps, "unit_cost"),
		maskAmount:   fieldMasked(caps, "amount"),
	}

	lines, err := s.store.TraceLines(ctx, tenantID, documentID)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}

	var (
		ledgerByLine  = make(map[int64]map[int]struct{})
		allDirections = make(map[int]struct{})
		postingID     int64
	)
	postingID, err = s.store.ActivePosting(ctx, tenantID, documentID)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	if postingID != 0 {
		ledgerRows, err := s.store.TraceLedgerRows(ctx, tenantID, documentID, postingID)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		for _, row := range ledgerRows {
			if ledgerByLine[row.LineID] == nil {
				ledgerByLine[row.LineID] = make(map[int]struct{})
			}
			ledgerByLine[row.LineID][row.Direction] = struct{}{}
			allDirections[row.Direction] = struct{}{}
		}
	}

	sourcesByLine := make(map[int64][]TraceSourceDTO)
	consumedByLine := make(map[int64][]TraceConsumedByDTO)
	if postingID != 0 {
		sourceRows, err := s.store.TraceOutboundConsumptions(ctx, tenantID, documentID, postingID)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		for _, row := range sourceRows {
			list := sourcesByLine[row.OutLineID]
			if len(list) >= maxSourcesPerLine {
				run.truncated = true
				continue
			}
			sourceDoc := sourceDocFromRow(row)
			if !run.docAllowed(sourceDoc) {
				continue
			}
			if !run.reserve() {
				break
			}
			node := traceSourceNode{
				LotID: row.LotID, Quantity: row.Quantity, BatchNo: row.BatchNo,
				UnitCost: row.SourceUnitCost, Amount: &row.AllocatedAmount,
				OriginType: row.OriginType, OriginLotID: row.OriginLotID,
				InDocumentLineID: row.InDocumentLineID, Doc: sourceDoc,
			}
			dto := run.sourceDTO(node, 1)
			upstream, err := run.expand(node, 1)
			if err != nil {
				return nil, apperr.Internal("internal server error").WithCause(err)
			}
			dto.Upstream = upstream
			sourcesByLine[row.OutLineID] = append(list, dto)
		}

		consumedRows, err := s.store.TraceInboundConsumptions(ctx, tenantID, documentID, postingID)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		for _, row := range consumedRows {
			consumerDoc := &traceDocRow{
				ID: row.OutDocumentID, DocNo: row.DocNo, DocType: row.DocType,
				DocDate: row.DocDate, WarehouseID: row.WarehouseID,
			}
			if !run.docAllowed(consumerDoc) {
				continue
			}
			if !run.reserve() {
				break
			}
			dto := TraceConsumedByDTO{
				Document: run.docRef(consumerDoc),
				LineID:   idString(row.OutLineID),
				Quantity: dec.FormatQty(row.Quantity),
				Date:     row.DocDate.Format("2006-01-02"),
			}
			if !run.maskAmount {
				amount := dec.FormatAmount(row.AllocatedAmount)
				dto.Amount = &amount
			}
			consumedByLine[row.InLineID] = append(consumedByLine[row.InLineID], dto)
		}
	}

	docDirection := directionFromSet(allDirections)
	if docDirection == "" {
		docDirection = effectDirection(doc.DocType)
	}

	outLines := make([]TraceLineDTO, 0, len(lines))
	for _, line := range lines {
		lineDirection := directionFromSet(ledgerByLine[line.ID])
		if lineDirection == "" {
			lineDirection = effectDirection(doc.DocType)
		}
		sources := sourcesByLine[line.ID]
		if sources == nil {
			sources = []TraceSourceDTO{}
		}
		consumed := consumedByLine[line.ID]
		if consumed == nil {
			consumed = []TraceConsumedByDTO{}
		}
		hasData := len(sources) > 0 || len(consumed) > 0
		outLines = append(outLines, TraceLineDTO{
			LineID: idString(line.ID), LineNo: line.LineNo,
			ProductID: idString(line.ProductID), ProductCode: line.ProductCode,
			ProductName: line.ProductName, SKUID: idString(line.SKUID),
			UnitName: line.UnitName, Quantity: dec.FormatQty(line.Quantity),
			BatchNo: line.BatchNo, Direction: lineDirection,
			HasSourceData:  hasData,
			NoSourceReason: noSourceReason(doc.DocType, lineDirection, hasData),
			Sources:        sources, ConsumedBy: consumed,
		})
	}

	return &TraceDTO{
		Document: TraceDocumentDTO{
			ID: idString(doc.ID), DocNo: doc.DocNo, DocType: doc.DocType,
			DocDate: doc.DocDate.Format("2006-01-02"), Status: doc.Status,
			WarehouseID: idString(doc.WarehouseID), WarehouseName: doc.WarehouseName,
			Direction: docDirection,
		},
		Lines:     outLines,
		Truncated: run.truncated,
		NodeCount: run.nodes,
	}, nil
}

// expand follows origin_lot_id transfer chains and PRODUCTION_RECEIPT work
// orders. It stops at the configured depth/node caps and flags truncation.
func (r *traceRun) expand(node traceSourceNode, depth int) ([]TraceSourceDTO, error) {
	if depth >= r.depth {
		if node.OriginLotID != 0 || isProductionReceipt(node.Doc) {
			r.truncated = true
		}
		return nil, nil
	}

	out := make([]TraceSourceDTO, 0)
	if node.OriginLotID != 0 {
		lot, err := r.svc.store.TraceLot(r.ctx, r.tenantID, node.OriginLotID)
		if err != nil {
			return nil, err
		}
		if lot == nil {
			return out, nil
		}
		originDoc, err := r.loadDoc(lot.InDocumentID)
		if err != nil {
			return nil, err
		}
		if !r.docAllowed(originDoc) {
			return out, nil
		}
		child := traceSourceNode{
			LotID: lot.ID, Quantity: node.Quantity, BatchNo: lot.BatchNo,
			UnitCost: lot.UnitCost, OriginType: lot.OriginType,
			OriginLotID: lot.OriginLotID, InDocumentLineID: lot.InDocumentLineID,
			Doc: originDoc,
		}
		if !r.reserve() {
			return out, nil
		}
		dto := r.sourceDTO(child, depth+1)
		upstream, err := r.expand(child, depth+1)
		if err != nil {
			return nil, err
		}
		dto.Upstream = upstream
		return append(out, dto), nil
	}

	if !isProductionReceipt(node.Doc) {
		return out, nil
	}
	remaining := r.maxNodes - r.nodes
	if remaining < 1 {
		r.truncated = true
		return out, nil
	}
	components, err := r.svc.store.TraceProductionComponents(r.ctx, r.tenantID, node.Doc.SourceDocID, remaining)
	if err != nil {
		return nil, err
	}
	for _, c := range components {
		componentDoc := componentDocFromRow(c)
		if !r.docAllowed(componentDoc) {
			continue
		}
		if !r.reserve() {
			break
		}
		child := traceSourceNode{
			LotID: c.LotID, Quantity: c.Quantity, BatchNo: c.BatchNo,
			UnitCost: c.SourceUnitCost, Amount: &c.AllocatedAmount,
			OriginType: c.OriginType, OriginLotID: c.OriginLotID,
			InDocumentLineID: c.InDocumentLineID, Doc: componentDoc,
		}
		dto := r.sourceDTO(child, depth+1)
		upstream, err := r.expand(child, depth+1)
		if err != nil {
			return nil, err
		}
		dto.Upstream = upstream
		out = append(out, dto)
	}
	return out, nil
}

func (r *traceRun) reserve() bool {
	if r.nodes >= r.maxNodes {
		r.truncated = true
		return false
	}
	r.nodes++
	return true
}

func (r *traceRun) sourceDTO(n traceSourceNode, depth int) TraceSourceDTO {
	dto := TraceSourceDTO{
		LotID: idString(n.LotID), Quantity: dec.FormatQty(n.Quantity),
		BatchNo: n.BatchNo, OriginType: n.OriginType,
		Upstream: []TraceSourceDTO{}, Depth: depth,
	}
	if !r.maskUnitCost {
		cost := dec.FormatCost(n.UnitCost)
		dto.UnitCost = &cost
	}
	if !r.maskAmount {
		amount := n.Amount
		if amount == nil {
			computed := n.Quantity.Mul(n.UnitCost).Round(dec.ScaleAmount)
			amount = &computed
		}
		formatted := dec.FormatAmount(*amount)
		dto.Amount = &formatted
	}
	if n.Doc != nil {
		dto.Document = r.docRef(n.Doc)
		dto.LineID = idString(n.InDocumentLineID)
	}
	return dto
}

func (r *traceRun) docRef(doc *traceDocRow) *TraceDocRefDTO {
	if doc == nil {
		return nil
	}
	return &TraceDocRefDTO{
		ID: idString(doc.ID), DocNo: doc.DocNo, DocType: doc.DocType,
		DocDate: doc.DocDate.Format("2006-01-02"),
	}
}

func (r *traceRun) loadDoc(documentID int64) (*traceDocRow, error) {
	if documentID == 0 {
		return nil, nil
	}
	return r.svc.store.TraceDocument(r.ctx, r.tenantID, documentID)
}

func (r *traceRun) docAllowed(doc *traceDocRow) bool {
	if doc == nil {
		return true
	}
	if !r.svc.canViewDocument(r.caps, doc) {
		return false
	}
	if doc.WarehouseID != 0 && !scope.Contains(r.warehouseIDs, r.restricted, doc.WarehouseID) {
		return false
	}
	return true
}

func (s *Service) canViewDocument(caps *authx.Capabilities, doc *traceDocRow) bool {
	if doc == nil {
		return true
	}
	if s.documentAccess != nil && !s.documentAccess(caps, doc.DocType, doc.WarehouseID) {
		return false
	}
	if doc.WarehouseID != 0 {
		ids, restricted := scope.WarehouseIDs(caps, ScopeStock, ScopeLedger)
		if !scope.Contains(ids, restricted, doc.WarehouseID) {
			return false
		}
	}
	return true
}

func fieldMasked(caps *authx.Capabilities, field string) bool {
	access := caps.FieldAccess(PolicyLedger, field)
	return access == policy.AccessMasked || access == policy.AccessHidden
}

func directionFromSet(dirs map[int]struct{}) string {
	if len(dirs) == 0 {
		return ""
	}
	if len(dirs) > 1 {
		return "NONE"
	}
	for direction := range dirs {
		if direction > 0 {
			return "IN"
		}
		return "OUT"
	}
	return "NONE"
}

func effectDirection(docType string) string {
	switch docType {
	case "PURCHASE_RECEIPT", "SALES_RETURN", "RETAIL_RETURN", "OTHER_IN",
		"PRODUCTION_RECEIPT", "PRODUCTION_RETURN":
		return "IN"
	case "PURCHASE_RETURN", "SALES_DELIVERY", "RETAIL_SALE", "OTHER_OUT", "PRODUCTION_ISSUE":
		return "OUT"
	default:
		return "NONE"
	}
}

func noSourceReason(docType, direction string, hasData bool) string {
	if hasData {
		return ""
	}
	if docType == "SALES_ORDER" || docType == "STOCKTAKE_ENTRY" {
		return "NO_INVENTORY_EFFECT"
	}
	switch direction {
	case "OUT":
		return "HISTORICAL"
	case "IN":
		return "NOT_CONSUMED"
	default:
		return ""
	}
}

func isProductionReceipt(doc *traceDocRow) bool {
	return doc != nil && doc.DocType == "PRODUCTION_RECEIPT" && doc.SourceDocID != 0
}

func sourceDocFromRow(row traceSourceRow) *traceDocRow {
	if row.DocID == 0 {
		return nil
	}
	doc := &traceDocRow{
		ID: row.DocID, DocNo: row.DocNo, DocType: row.DocType,
		WarehouseID: row.WarehouseID, SourceDocID: row.SourceDocID,
	}
	if row.DocDate != nil {
		doc.DocDate = *row.DocDate
	}
	return doc
}

func componentDocFromRow(row traceComponentRow) *traceDocRow {
	if row.DocID == 0 {
		return nil
	}
	doc := &traceDocRow{
		ID: row.DocID, DocNo: row.DocNo, DocType: row.DocType,
		WarehouseID: row.WarehouseID, SourceDocID: row.SourceDocID,
	}
	if row.DocDate != nil {
		doc.DocDate = *row.DocDate
	}
	return doc
}

type traceRequest struct {
	ID       string `path:"id"`
	Depth    string `query:"depth" doc:"Upstream depth 1-5 (default 3)"`
	MaxNodes string `query:"max_nodes" doc:"Maximum returned nodes 1-500 (default 200)"`
}

func registerTrace(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "inventory.document.trace",
		Method:      http.MethodGet,
		Path:        "/api/v1/inventory/documents/{id}/trace",
		Summary:     "Trace inventory sources and consumers of a document",
		Tags:        []string{"inventory"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *traceRequest) (*httpx.Item[*TraceDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("inventory service is not configured")
		}
		documentID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		opts := TraceOptions{Depth: defaultTraceDepth, MaxNodes: defaultMaxNodes}
		if raw := strings.TrimSpace(in.Depth); raw != "" {
			depth, err := strconv.Atoi(raw)
			if err != nil || depth < 1 || depth > maxTraceDepth {
				return nil, apperr.Validation("depth must be between 1 and 5")
			}
			opts.Depth = depth
		}
		if raw := strings.TrimSpace(in.MaxNodes); raw != "" {
			maxNodes, err := strconv.Atoi(raw)
			if err != nil || maxNodes < 1 || maxNodes > maxTraceNodes {
				return nil, apperr.Validation("max_nodes must be between 1 and 500")
			}
			opts.MaxNodes = maxNodes
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.Trace(ctx, tenantID, authx.CapabilitiesFrom(ctx), documentID, opts)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), out), nil
	})
}
