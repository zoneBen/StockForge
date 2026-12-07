package purchasing

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/modules/inventory"
)

// approve dispatches the inventory posting and source-link bookkeeping for one
// document type. It returns the AR/AP debt amount and non-fatal notes.
func (s *Service) approve(ctx context.Context, tx *sql.Tx, doc *Document, lines []Line, actorID int64) (decimal.Decimal, []string, error) {
	spec, ok := LookupSpec(doc.DocType)
	if !ok {
		return decimal.Zero, nil, apperr.Validation("unsupported document type: " + doc.DocType)
	}
	switch doc.DocType {
	case DocTypePurchaseReceipt:
		plans, err := inboundCostPlans(lines)
		if err != nil {
			return decimal.Zero, nil, err
		}
		if err := s.postPlans(ctx, tx, doc, plans, 1, actorID); err != nil {
			return decimal.Zero, nil, err
		}
		// M2-B AP foundation: an approved receipt is a payable.
		return doc.TotalAmount, nil, nil

	case DocTypeOtherIn:
		plans, err := inboundCostPlans(lines)
		if err != nil {
			return decimal.Zero, nil, err
		}
		return decimal.Zero, nil, s.postPlans(ctx, tx, doc, plans, 1, actorID)

	case DocTypeOtherOut:
		plans := averageCostPlans(lines)
		return decimal.Zero, nil, s.postPlans(ctx, tx, doc, plans, -1, actorID)

	case DocTypeSalesOrder:
		// Orders do not affect stock or debt; delivery docs update fulfillment.
		return decimal.Zero, nil, nil

	case DocTypeSalesDelivery:
		if doc.SourceDocID != 0 {
			source, sourceLines, links, err := s.validateDeliverySource(ctx, tx, doc, lines)
			if err != nil {
				return decimal.Zero, nil, err
			}
			if err := s.postPlans(ctx, tx, doc, averageCostPlans(lines), -1, actorID); err != nil {
				return decimal.Zero, nil, err
			}
			if err := s.applySourceLinks(ctx, tx, doc, source, sourceLines, links, true); err != nil {
				return decimal.Zero, nil, err
			}
		} else if err := s.postPlans(ctx, tx, doc, averageCostPlans(lines), -1, actorID); err != nil {
			return decimal.Zero, nil, err
		}
		// A filled shipping fee is a payable to the courier company.
		if err := s.createCourierFeeBill(ctx, tx, doc, actorID); err != nil {
			return decimal.Zero, nil, err
		}
		return doc.TotalAmount, nil, nil

	case DocTypeSalesReturn:
		plans, warnings := []postingPlan(nil), []string(nil)
		if doc.SourceDocID != 0 {
			source, sourceLines, links, err := s.validateReturnSource(ctx, tx, doc, lines, DocTypeSalesDelivery)
			if err != nil {
				return decimal.Zero, nil, err
			}
			plans, warnings, err = s.returnCostPlans(ctx, tx, doc, lines, source, links, -1)
			if err != nil {
				return decimal.Zero, nil, err
			}
			if err := s.postPlans(ctx, tx, doc, plans, 1, actorID); err != nil {
				return decimal.Zero, nil, err
			}
			if err := s.applySourceLinks(ctx, tx, doc, source, sourceLines, links, false); err != nil {
				return decimal.Zero, nil, err
			}
		} else {
			var err error
			plans, err = s.noSourceReturnPlans(ctx, tx, doc, lines)
			if err != nil {
				return decimal.Zero, nil, err
			}
			warnings = []string{"no source document; used the current average cost"}
			if err := s.postPlans(ctx, tx, doc, plans, 1, actorID); err != nil {
				return decimal.Zero, nil, err
			}
		}
		return doc.TotalAmount.Neg(), warnings, nil

	case DocTypePurchaseReturn:
		plans, warnings := []postingPlan(nil), []string(nil)
		if doc.SourceDocID != 0 {
			source, sourceLines, links, err := s.validateReturnSource(ctx, tx, doc, lines, DocTypePurchaseReceipt)
			if err != nil {
				return decimal.Zero, nil, err
			}
			plans, warnings, err = s.returnCostPlans(ctx, tx, doc, lines, source, links, 1)
			if err != nil {
				return decimal.Zero, nil, err
			}
			if err := s.postPlans(ctx, tx, doc, plans, -1, actorID); err != nil {
				return decimal.Zero, nil, err
			}
			if err := s.applySourceLinks(ctx, tx, doc, source, sourceLines, links, false); err != nil {
				return decimal.Zero, nil, err
			}
		} else {
			var err error
			plans, err = s.noSourceReturnPlans(ctx, tx, doc, lines)
			if err != nil {
				return decimal.Zero, nil, err
			}
			warnings = []string{"no source document; used the current average cost"}
			if err := s.postPlans(ctx, tx, doc, plans, -1, actorID); err != nil {
				return decimal.Zero, nil, err
			}
		}
		return doc.TotalAmount.Neg(), warnings, nil

	case DocTypeTransfer:
		postingID, err := s.posting.CreatePostingTx(ctx, tx, doc.TenantID, doc.ID, s.now.Now())
		if err != nil {
			return decimal.Zero, nil, mapPostingError(err)
		}
		transferLines := make([]inventory.TransferLine, 0, len(lines))
		for _, line := range lines {
			transferLines = append(transferLines, inventory.TransferLine{
				DocumentLineID:    line.ID,
				ProductID:         line.ProductID,
				SKUID:             line.SKUID,
				SourceWarehouseID: doc.WarehouseID,
				TargetWarehouseID: line.TargetWarehouseID,
				BaseQuantity:      line.BaseQuantity,
				BatchNo:           line.BatchNo,
			})
		}
		err = s.posting.PostTransferTx(ctx, tx, doc.TenantID, postingID, inventory.PostingDocument{
			ID: doc.ID, DocNo: doc.DocNo, DocType: doc.DocType, OccurredAt: doc.DocDate,
		}, transferLines, actorID)
		return decimal.Zero, nil, mapPostingError(err)

	case DocTypeStocktakeAdjust:
		postingID, err := s.posting.CreatePostingTx(ctx, tx, doc.TenantID, doc.ID, s.now.Now())
		if err != nil {
			return decimal.Zero, nil, mapPostingError(err)
		}
		adjustLines := make([]inventory.AdjustmentLine, 0, len(lines))
		for _, line := range lines {
			if line.CountedQuantity == nil {
				return decimal.Zero, nil, apperr.Validation("counted_quantity is required")
			}
			// The stock balance is in base units, so compare the converted
			// base quantity rather than the entered-unit count.
			adjustLines = append(adjustLines, inventory.AdjustmentLine{
				DocumentLineID:  line.ID,
				ProductID:       line.ProductID,
				SKUID:           line.SKUID,
				WarehouseID:     doc.WarehouseID,
				CountedQuantity: line.BaseQuantity,
				BatchNo:         line.BatchNo,
			})
		}
		err = s.posting.PostAdjustmentTx(ctx, tx, doc.TenantID, postingID, inventory.PostingDocument{
			ID: doc.ID, DocNo: doc.DocNo, DocType: doc.DocType, OccurredAt: doc.DocDate,
		}, adjustLines, actorID)
		return decimal.Zero, nil, mapPostingError(err)

	case DocTypeStocktakeEntry:
		return decimal.Zero, nil, nil

	case DocTypeRetailSale:
		// Counter sale: outbound at the moving-average cost, no partner and no
		// AR. paid_amount/debt_amount are set by the caller (immediate paid).
		return decimal.Zero, nil, s.postPlans(ctx, tx, doc, averageCostPlans(lines), -1, actorID)

	case DocTypeRetailReturn:
		// Retail return is always linked to the original retail sale. Stock
		// comes back at the source sale line's ledger cost (falling back to the
		// current average with a warning); the refund amount was already priced
		// from the source sale unit price during prepare.
		source, sourceLines, links, err := s.validateReturnSource(ctx, tx, doc, lines, DocTypeRetailSale)
		if err != nil {
			return decimal.Zero, nil, err
		}
		plans, warnings, err := s.returnCostPlans(ctx, tx, doc, lines, source, links, -1)
		if err != nil {
			return decimal.Zero, nil, err
		}
		if err := s.postPlans(ctx, tx, doc, plans, 1, actorID); err != nil {
			return decimal.Zero, nil, err
		}
		if err := s.applySourceLinks(ctx, tx, doc, source, sourceLines, links, false); err != nil {
			return decimal.Zero, nil, err
		}
		return decimal.Zero, warnings, nil

	default:
		_ = spec
		return decimal.Zero, nil, apperr.Validation("unsupported document type: " + doc.DocType)
	}
}

func (s *Service) ensureNoDownstream(ctx context.Context, tx *sql.Tx, doc *Document) error {
	has, err := s.store.HasDownstream(ctx, tx, doc.TenantID, doc.ID)
	if err != nil {
		return internal(err)
	}
	if has {
		return invalidState("document has downstream documents or consumed inventory; unapprove or void them first")
	}
	return nil
}

// reverse undoes inventory and source-link effects for an approved document.
func (s *Service) reverse(ctx context.Context, tx *sql.Tx, doc *Document, lines []Line, actorID int64) error {
	spec, ok := LookupSpec(doc.DocType)
	if !ok {
		return apperr.Validation("unsupported document type: " + doc.DocType)
	}
	if spec.Effect != EffectNone {
		if err := s.posting.ReverseDocumentTx(ctx, tx, doc.TenantID, doc.ID, actorID); err != nil {
			return mapPostingError(err)
		}
	}
	if doc.DocType == DocTypeSalesDelivery {
		if err := s.removeCourierFeeBill(ctx, tx, doc); err != nil {
			return err
		}
	}
	return s.reverseSourceLinks(ctx, tx, doc, lines)
}

// postingPlan is one line to post with a resolved cost snapshot.
type postingPlan struct {
	line     Line
	unitCost decimal.Decimal
	explicit bool
}

func inboundCostPlans(lines []Line) ([]postingPlan, error) {
	plans := make([]postingPlan, 0, len(lines))
	for _, line := range lines {
		cost, err := CostPerBaseUnit(line.Amount, line.BaseQuantity)
		if err != nil {
			return nil, apperr.Validation("line " + strconv.Itoa(line.LineNo) + " has an invalid base quantity")
		}
		plans = append(plans, postingPlan{line: line, unitCost: cost, explicit: true})
	}
	return plans, nil
}

func averageCostPlans(lines []Line) []postingPlan {
	plans := make([]postingPlan, 0, len(lines))
	for _, line := range lines {
		plans = append(plans, postingPlan{line: line, unitCost: decimal.Zero, explicit: false})
	}
	return plans
}

func (s *Service) returnCostPlans(ctx context.Context, tx *sql.Tx, doc *Document, lines []Line, source *Document, links []sourceLink, sourceDirection int) ([]postingPlan, []string, error) {
	plans := make([]postingPlan, 0, len(lines))
	warnings := make([]string, 0)
	for _, line := range lines {
		cost, found, err := s.store.SourceLedgerCost(ctx, tx, doc.TenantID, source.ID, line.SourceLineID, sourceDirection)
		if err != nil {
			return nil, nil, internal(err)
		}
		explicit := found
		if !found {
			if sourceDirection < 0 {
				// Purchase return outbound: fall back to the current average.
				cost = decimal.Zero
				explicit = false
			} else {
				// Sales return inbound: inbound needs a concrete cost.
				cost, err = s.posting.AverageCostTx(ctx, tx, doc.TenantID, line.ProductID, line.SKUID, doc.WarehouseID)
				if err != nil {
					return nil, nil, mapPostingError(err)
				}
				explicit = true
			}
			warnings = append(warnings, fmt.Sprintf("line %d: original cost not found; used current average cost", line.LineNo))
		}
		plans = append(plans, postingPlan{line: line, unitCost: cost, explicit: explicit})
	}
	return plans, warnings, nil
}

// noSourceReturnPlans prices returns without an upstream document. A sales
// return is inbound, so it needs the current average cost explicitly; a
// purchase return is outbound and simply uses the balance average.
func (s *Service) noSourceReturnPlans(ctx context.Context, tx *sql.Tx, doc *Document, lines []Line) ([]postingPlan, error) {
	plans := make([]postingPlan, 0, len(lines))
	for _, line := range lines {
		if doc.DocType == DocTypeSalesReturn {
			cost, err := s.posting.AverageCostTx(ctx, tx, doc.TenantID, line.ProductID, line.SKUID, doc.WarehouseID)
			if err != nil {
				return nil, mapPostingError(err)
			}
			plans = append(plans, postingPlan{line: line, unitCost: cost, explicit: true})
			continue
		}
		plans = append(plans, postingPlan{line: line, unitCost: decimal.Zero, explicit: false})
	}
	return plans, nil
}

func (s *Service) postPlans(ctx context.Context, tx *sql.Tx, doc *Document, plans []postingPlan, direction int, actorID int64) error {
	postingID, err := s.posting.CreatePostingTx(ctx, tx, doc.TenantID, doc.ID, s.now.Now())
	if err != nil {
		return mapPostingError(err)
	}
	postingLines := make([]inventory.PostingLine, 0, len(plans))
	for _, plan := range plans {
		postingLine := inventory.PostingLine{
			DocumentLineID: plan.line.ID,
			ProductID:      plan.line.ProductID,
			ProductCode:    plan.line.ProductCode,
			ProductName:    plan.line.ProductName,
			WarehouseName:  doc.WarehouseName,
			SKUID:          plan.line.SKUID,
			WarehouseID:    doc.WarehouseID,
			BaseQuantity:   plan.line.BaseQuantity,
			UnitCost:       plan.unitCost,
			ExplicitCost:   plan.explicit,
			BatchNo:        plan.line.BatchNo,
		}
		// A sourced purchase return consumes only the lots created by the
		// original receipt line, never another receipt's stock.
		if doc.DocType == DocTypePurchaseReturn && doc.SourceDocID != 0 {
			postingLine.SourceDocumentID = doc.SourceDocID
			postingLine.SourceLineID = plan.line.SourceLineID
		}
		postingLines = append(postingLines, postingLine)
	}
	if err := s.posting.PostTx(ctx, tx, inventory.PostingInput{
		TenantID:  doc.TenantID,
		PostingID: postingID,
		Document: inventory.PostingDocument{
			ID: doc.ID, DocNo: doc.DocNo, DocType: doc.DocType, OccurredAt: doc.DocDate,
		},
		Lines:     postingLines,
		Direction: direction,
		BizType:   doc.DocType,
		ActorID:   actorID,
	}); err != nil {
		return mapPostingError(err)
	}
	return nil
}
