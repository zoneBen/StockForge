package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
)

// RelationDocRef identifies a document in a cross-document relationship.
type RelationDocRef struct {
	ID      string `json:"id"`
	DocNo   string `json:"doc_no"`
	DocType string `json:"doc_type"`
	DocDate string `json:"doc_date"`
	Status  string `json:"status"`
}

// RelatedLineDTO is one line of a downstream (or upstream) document that
// references the host document line.
type RelatedLineDTO struct {
	Document     RelationDocRef `json:"document"`
	LineID       string         `json:"line_id"`
	LineNo       int            `json:"line_no"`
	Quantity     string         `json:"quantity"`
	BaseQuantity string         `json:"base_quantity"`
	UnitName     string         `json:"unit_name"`
	BaseUnitName string         `json:"base_unit_name"`
}

// FulfillmentLineDTO reports how much of one order line has been fulfilled or
// returned, and by which documents.
type FulfillmentLineDTO struct {
	LineID            string           `json:"line_id"`
	LineNo            int              `json:"line_no"`
	ProductCode       string           `json:"product_code"`
	ProductName       string           `json:"product_name"`
	UnitName          string           `json:"unit_name"`
	BaseUnitName      string           `json:"base_unit_name"`
	Quantity          string           `json:"quantity"`
	BaseQuantity      string           `json:"base_quantity"`
	FulfilledQuantity string           `json:"fulfilled_quantity"`
	ReturnedQuantity  string           `json:"returned_quantity"`
	RemainingQuantity string           `json:"remaining_quantity"`
	FulfillmentStatus string           `json:"fulfillment_status"`
	Deliveries        []RelatedLineDTO `json:"deliveries"`
	Returns           []RelatedLineDTO `json:"returns"`
}

// DocumentRelationsDTO is the cross-document relation payload for one
// document: its upstream source, downstream documents and per-line
// fulfillment detail.
type DocumentRelationsDTO struct {
	Document          RelationDocRef       `json:"document"`
	FulfillmentStatus string               `json:"fulfillment_status"`
	Source            *RelationDocRef      `json:"source"`
	Related           []RelationDocRef     `json:"related"`
	Lines             []FulfillmentLineDTO `json:"lines"`
}

type relationLineRow struct {
	LineID       int64
	LineNo       int
	ProductCode  string
	ProductName  string
	UnitName     string
	BaseUnitName string
	Quantity     decimal.Decimal
	BaseQuantity decimal.Decimal
	Fulfilled    decimal.Decimal
	Returned     decimal.Decimal
}

type relatedLineRow struct {
	SourceLineID int64
	LineID       int64
	LineNo       int
	Quantity     decimal.Decimal
	BaseQuantity decimal.Decimal
	UnitName     string
	BaseUnitName string
	Doc          RelationDocRef
}

// Relations returns the source document, downstream documents and per-line
// fulfillment breakdown for one document.
func (s *Service) Relations(ctx context.Context, tenantID int64, caps *authx.Capabilities, documentID int64) (*DocumentRelationsDTO, error) {
	if documentID <= 0 {
		return nil, apperr.Validation("document_id is invalid")
	}
	doc, err := s.store.GetDocument(ctx, s.store.db, tenantID, documentID, false)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("document not found")
		}
		return nil, internal(err)
	}
	if err := ensureDocScope(caps, doc); err != nil {
		return nil, err
	}
	if err := requireAction(caps, doc.DocType, "view"); err != nil {
		return nil, err
	}

	out := &DocumentRelationsDTO{
		Document: RelationDocRef{
			ID:      idString(doc.ID),
			DocNo:   doc.DocNo,
			DocType: doc.DocType,
			DocDate: doc.DocDate.UTC().Format("2006-01-02"),
			Status:  doc.Status,
		},
		FulfillmentStatus: doc.FulfillmentStatus,
		Related:           make([]RelationDocRef, 0),
		Lines:             make([]FulfillmentLineDTO, 0),
	}

	if doc.SourceDocID != 0 {
		source, err := s.store.GetDocument(ctx, s.store.db, tenantID, doc.SourceDocID, false)
		if err == nil {
			out.Source = &RelationDocRef{
				ID:      idString(source.ID),
				DocNo:   source.DocNo,
				DocType: source.DocType,
				DocDate: source.DocDate.UTC().Format("2006-01-02"),
				Status:  source.Status,
			}
		} else if !errors.Is(err, ErrNotFound) {
			return nil, internal(err)
		}
	}

	lines, err := s.relationLines(ctx, tenantID, documentID)
	if err != nil {
		return nil, internal(err)
	}
	related, err := s.relatedLines(ctx, tenantID, documentID)
	if err != nil {
		return nil, internal(err)
	}

	bySource := make(map[int64][]RelatedLineDTO)
	seenDocs := make(map[string]struct{})
	for _, row := range related {
		dto := RelatedLineDTO{
			Document:     row.Doc,
			LineID:       idString(row.LineID),
			LineNo:       row.LineNo,
			Quantity:     dec.FormatQty(row.Quantity),
			BaseQuantity: dec.FormatQty(row.BaseQuantity),
			UnitName:     row.UnitName,
			BaseUnitName: row.BaseUnitName,
		}
		bySource[row.SourceLineID] = append(bySource[row.SourceLineID], dto)
		if _, ok := seenDocs[row.Doc.ID]; !ok {
			seenDocs[row.Doc.ID] = struct{}{}
			out.Related = append(out.Related, row.Doc)
		}
	}

	for _, line := range lines {
		remaining := line.BaseQuantity.Sub(line.Fulfilled).Sub(line.Returned)
		if remaining.IsNegative() {
			remaining = decimal.Zero
		}
		status := "NONE"
		switch {
		case line.Fulfilled.GreaterThanOrEqual(line.BaseQuantity) && line.BaseQuantity.IsPositive():
			status = "COMPLETE"
		case line.Fulfilled.IsPositive():
			status = "PARTIAL"
		}
		dto := FulfillmentLineDTO{
			LineID:            idString(line.LineID),
			LineNo:            line.LineNo,
			ProductCode:       line.ProductCode,
			ProductName:       line.ProductName,
			UnitName:          line.UnitName,
			BaseUnitName:      line.BaseUnitName,
			Quantity:          dec.FormatQty(line.Quantity),
			BaseQuantity:      dec.FormatQty(line.BaseQuantity),
			FulfilledQuantity: dec.FormatQty(line.Fulfilled),
			ReturnedQuantity:  dec.FormatQty(line.Returned),
			RemainingQuantity: dec.FormatQty(remaining),
			FulfillmentStatus: status,
			Deliveries:        make([]RelatedLineDTO, 0),
			Returns:           make([]RelatedLineDTO, 0),
		}
		for _, child := range bySource[line.LineID] {
			if isReturnDocType(child.Document.DocType) {
				dto.Returns = append(dto.Returns, child)
			} else {
				dto.Deliveries = append(dto.Deliveries, child)
			}
		}
		out.Lines = append(out.Lines, dto)
	}
	return out, nil
}

func (s *Service) relationLines(ctx context.Context, tenantID, documentID int64) ([]relationLineRow, error) {
	rows, err := s.store.db.QueryContext(ctx, `
		SELECT l.id, l.line_no, p.code, p.name,
		       COALESCE(u.name, ''), COALESCE(bu.name, ''),
		       l.quantity, l.base_quantity, l.fulfilled_quantity, l.returned_quantity
		FROM biz_document_line l
		JOIN md_product p ON p.tenant_id = l.tenant_id AND p.id = l.product_id
		LEFT JOIN md_unit u ON u.tenant_id = l.tenant_id AND u.id = l.unit_id
		LEFT JOIN md_unit bu ON bu.tenant_id = p.tenant_id AND bu.id = p.base_unit_id
		WHERE l.tenant_id = ? AND l.document_id = ?
		ORDER BY l.line_no, l.id`, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("load relation lines: %w", err)
	}
	defer rows.Close()
	out := make([]relationLineRow, 0)
	for rows.Next() {
		var (
			row                 relationLineRow
			quantity, baseQty   string
			fulfilled, returned string
		)
		if err := rows.Scan(&row.LineID, &row.LineNo, &row.ProductCode, &row.ProductName,
			&row.UnitName, &row.BaseUnitName, &quantity, &baseQty, &fulfilled, &returned); err != nil {
			return nil, fmt.Errorf("scan relation line: %w", err)
		}
		if row.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if row.BaseQuantity, err = dec.FromDB(baseQty); err != nil {
			return nil, err
		}
		if row.Fulfilled, err = dec.FromDB(fulfilled); err != nil {
			return nil, err
		}
		if row.Returned, err = dec.FromDB(returned); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) relatedLines(ctx context.Context, tenantID, documentID int64) ([]relatedLineRow, error) {
	rows, err := s.store.db.QueryContext(ctx, `
		SELECT l.source_line_id, l.id, l.line_no, l.quantity, l.base_quantity,
		       COALESCE(u.name, ''), COALESCE(bu.name, ''),
		       d.id, d.doc_no, d.doc_type, d.doc_date, d.status
		FROM biz_document_line l
		JOIN biz_document d ON d.tenant_id = l.tenant_id AND d.id = l.document_id
		JOIN md_product p ON p.tenant_id = l.tenant_id AND p.id = l.product_id
		LEFT JOIN md_unit u ON u.tenant_id = l.tenant_id AND u.id = l.unit_id
		LEFT JOIN md_unit bu ON bu.tenant_id = p.tenant_id AND bu.id = p.base_unit_id
		WHERE l.tenant_id = ? AND d.source_doc_id = ?
		  AND d.deleted_at IS NULL AND l.source_line_id IS NOT NULL
		ORDER BY d.doc_date, d.id, l.line_no`, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("load related lines: %w", err)
	}
	defer rows.Close()
	out := make([]relatedLineRow, 0)
	for rows.Next() {
		var (
			row               relatedLineRow
			sourceLineID      sql.NullInt64
			quantity, baseQty string
			docID             int64
			docDate           sql.NullTime
		)
		if err := rows.Scan(&sourceLineID, &row.LineID, &row.LineNo, &quantity, &baseQty,
			&row.UnitName, &row.BaseUnitName,
			&docID, &row.Doc.DocNo, &row.Doc.DocType, &docDate, &row.Doc.Status); err != nil {
			return nil, fmt.Errorf("scan related line: %w", err)
		}
		if !sourceLineID.Valid {
			continue
		}
		row.SourceLineID = sourceLineID.Int64
		if row.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if row.BaseQuantity, err = dec.FromDB(baseQty); err != nil {
			return nil, err
		}
		row.Doc.ID = idString(docID)
		if docDate.Valid {
			row.Doc.DocDate = docDate.Time.UTC().Format("2006-01-02")
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func isReturnDocType(docType string) bool {
	switch docType {
	case DocTypeSalesReturn, DocTypePurchaseReturn, DocTypeRetailReturn:
		return true
	default:
		return false
	}
}
