package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
)

// sourceLink is one validated line-to-source-line allocation.
type sourceLink struct {
	LineID    int64
	ProductID int64
	SKUID     int64
	Quantity  decimal.Decimal
}

func (s *Service) lockSource(ctx context.Context, tx *sql.Tx, doc *Document, expectedType string) (*Document, map[int64]SourceLine, error) {
	if doc.SourceDocID == 0 {
		return nil, nil, apperr.Validation("source_doc_id is required for " + doc.DocType)
	}
	source, err := s.store.GetDocument(ctx, tx, doc.TenantID, doc.SourceDocID, true)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil, apperr.Validation("source document not found")
		}
		return nil, nil, internal(err)
	}
	if source.DocType != expectedType {
		return nil, nil, apperr.Validation("source document must be " + expectedType)
	}
	if !sourceUsable(source.Status) {
		return nil, nil, invalidState("source document must be approved")
	}
	if source.PartnerID != doc.PartnerID {
		return nil, nil, apperr.Validation("source document partner does not match")
	}
	lines, err := s.store.LockSourceLines(ctx, tx, doc.TenantID, source.ID)
	if err != nil {
		return nil, nil, internal(err)
	}
	return source, lines, nil
}

func (s *Service) validateDeliverySource(ctx context.Context, tx *sql.Tx, doc *Document, lines []Line) (*Document, map[int64]SourceLine, []sourceLink, error) {
	source, sourceLines, err := s.lockSource(ctx, tx, doc, DocTypeSalesOrder)
	if err != nil {
		return nil, nil, nil, err
	}
	if source.WarehouseID != doc.WarehouseID {
		return nil, nil, nil, apperr.Validation("delivery warehouse must match the sales order warehouse")
	}
	links, err := validateLinks(doc, lines, sourceLines, false)
	if err != nil {
		return nil, nil, nil, err
	}
	return source, sourceLines, links, nil
}

func (s *Service) validateReturnSource(ctx context.Context, tx *sql.Tx, doc *Document, lines []Line, expectedType string) (*Document, map[int64]SourceLine, []sourceLink, error) {
	source, sourceLines, err := s.lockSource(ctx, tx, doc, expectedType)
	if err != nil {
		return nil, nil, nil, err
	}
	links, err := validateLinks(doc, lines, sourceLines, true)
	if err != nil {
		return nil, nil, nil, err
	}
	return source, sourceLines, links, nil
}

func validateLinks(doc *Document, lines []Line, sourceLines map[int64]SourceLine, isReturn bool) ([]sourceLink, error) {
	requested := make(map[int64]decimal.Decimal)
	links := make([]sourceLink, 0, len(lines))
	for _, line := range lines {
		if line.SourceLineID == 0 {
			return nil, apperr.Validation("source_line_id is required when source_doc_id is set").
				WithField("lines["+strconv.Itoa(line.LineNo)+"].source_line_id", "required")
		}
		source, ok := sourceLines[line.SourceLineID]
		if !ok {
			return nil, apperr.Validation("source line does not belong to the source document")
		}
		if source.ProductID != line.ProductID {
			return nil, apperr.Validation("source line product does not match")
		}
		if line.SKUID != 0 && source.SKUID != 0 && line.SKUID != source.SKUID {
			return nil, apperr.Validation("source line SKU does not match")
		}
		requested[line.SourceLineID] = requested[line.SourceLineID].Add(line.BaseQuantity)
		links = append(links, sourceLink{
			LineID: line.SourceLineID, ProductID: line.ProductID, SKUID: line.SKUID, Quantity: line.BaseQuantity,
		})
	}
	for lineID, qty := range requested {
		source := sourceLines[lineID]
		already := source.Fulfilled
		if isReturn {
			already = source.Returned
		}
		if err := ValidateSourceQuantity(source.BaseQuantity, already, qty); err != nil {
			return nil, err
		}
	}
	_ = doc
	return links, nil
}

func (s *Service) applySourceLinks(ctx context.Context, tx *sql.Tx, doc *Document, source *Document, sourceLines map[int64]SourceLine, links []sourceLink, fulfillment bool) error {
	for _, link := range links {
		var err error
		if fulfillment {
			err = s.store.UpdateLineQuantities(ctx, tx, doc.TenantID, link.LineID, link.Quantity, decimal.Zero)
			if err == nil {
				line := sourceLines[link.LineID]
				line.Fulfilled = line.Fulfilled.Add(link.Quantity)
				sourceLines[link.LineID] = line
			}
		} else {
			err = s.store.UpdateLineQuantities(ctx, tx, doc.TenantID, link.LineID, decimal.Zero, link.Quantity)
			if err == nil {
				line := sourceLines[link.LineID]
				line.Returned = line.Returned.Add(link.Quantity)
				sourceLines[link.LineID] = line
			}
		}
		if err != nil {
			return mapStoreError(err)
		}
	}
	if fulfillment {
		status := FulfillmentFor(sourceLines)
		if err := s.store.UpdateDocumentFulfillment(ctx, tx, doc.TenantID, source.ID, status); err != nil {
			return mapStoreError(err)
		}
	}
	return nil
}

func (s *Service) reverseSourceLinks(ctx context.Context, tx *sql.Tx, doc *Document, lines []Line) error {
	if doc.SourceDocID == 0 {
		return nil
	}
	source, err := s.store.GetDocument(ctx, tx, doc.TenantID, doc.SourceDocID, true)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.Conflict("source document is missing")
		}
		return internal(err)
	}
	sourceLines, err := s.store.LockSourceLines(ctx, tx, doc.TenantID, source.ID)
	if err != nil {
		return internal(err)
	}
	fulfillment := doc.DocType == DocTypeSalesDelivery
	for _, line := range lines {
		if line.SourceLineID == 0 {
			continue
		}
		if fulfillment {
			if err := s.store.UpdateLineQuantities(ctx, tx, doc.TenantID, line.SourceLineID, line.BaseQuantity.Neg(), decimal.Zero); err != nil {
				return mapStoreError(err)
			}
			sl := sourceLines[line.SourceLineID]
			sl.Fulfilled = sl.Fulfilled.Sub(line.BaseQuantity)
			sourceLines[line.SourceLineID] = sl
			continue
		}
		if err := s.store.UpdateLineQuantities(ctx, tx, doc.TenantID, line.SourceLineID, decimal.Zero, line.BaseQuantity.Neg()); err != nil {
			return mapStoreError(err)
		}
		sl := sourceLines[line.SourceLineID]
		sl.Returned = sl.Returned.Sub(line.BaseQuantity)
		sourceLines[line.SourceLineID] = sl
	}
	if fulfillment {
		status := FulfillmentFor(sourceLines)
		if err := s.store.UpdateDocumentFulfillment(ctx, tx, doc.TenantID, source.ID, status); err != nil {
			return mapStoreError(err)
		}
	}
	return nil
}
