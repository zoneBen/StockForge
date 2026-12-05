package purchasing

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/scope"
	"stockforge/server/internal/modules/masterdata"
)

// prepare validates input and builds the draft header and lines.
func (s *Service) prepare(ctx context.Context, tenantID int64, caps *authx.Capabilities, in DocumentInput) (*Document, []Line, error) {
	docType := normalizeDocType(in.DocType)
	if docType == "" {
		docType = DocTypePurchaseReceipt
	}
	spec, ok := LookupSpec(docType)
	if !ok {
		return nil, nil, apperr.Validation("unsupported document type: " + docType)
	}
	if in.DocDate.IsZero() {
		return nil, nil, apperr.Validation("doc_date is required")
	}
	if err := s.validatePeople(ctx, tenantID, in); err != nil {
		return nil, nil, err
	}
	if in.WarehouseID <= 0 {
		return nil, nil, apperr.Validation("warehouse_id is required")
	}
	if docType == DocTypeRetailReturn && in.SourceDocID == 0 {
		return nil, nil, apperr.Validation("source_doc_id is required for " + docType)
	}
	if len(in.Lines) == 0 {
		return nil, nil, apperr.Validation("at least one line is required")
	}
	if s.catalog == nil {
		return nil, nil, apperr.Internal("master data catalog is not configured")
	}

	var (
		partnerName string
		partnerID   int64
		partner     *masterdata.PartnerDTO
	)
	if spec.PartnerKind == "" {
		if in.PartnerID != 0 {
			return nil, nil, apperr.Validation("partner_id is not allowed for " + docType)
		}
	} else {
		if in.PartnerID <= 0 {
			return nil, nil, apperr.Validation("partner_id is required")
		}
		loadedPartner, err := s.catalog.GetPartner(ctx, tenantID, caps, in.PartnerID)
		if err != nil {
			return nil, nil, err
		}
		partner = loadedPartner
		if err := validPartnerType(spec.PartnerKind, partner.PartnerType); err != nil {
			return nil, nil, err
		}
		if !partner.Enabled {
			return nil, nil, apperr.Validation("partner is disabled")
		}
		if err := checkPartnerScope(caps, spec.Resource, in.PartnerID); err != nil {
			return nil, nil, err
		}
		partnerID = in.PartnerID
		partnerName = partner.Name
	}
	warehouse, err := s.catalog.GetWarehouse(ctx, tenantID, caps, in.WarehouseID)
	if err != nil {
		return nil, nil, err
	}
	if !warehouse.Enabled {
		return nil, nil, apperr.Validation("warehouse is disabled")
	}
	if err := checkWarehouseScope(caps, spec.Resource, in.WarehouseID); err != nil {
		return nil, nil, err
	}

	var sourceDoc *Document
	sourceLines := map[int64]SourceLine{}
	if in.SourceDocID != 0 {
		if len(spec.SourceTypes) == 0 {
			return nil, nil, apperr.Validation("source_doc_id is not supported for " + docType)
		}
		source, err := s.store.GetDocument(ctx, s.store.db, tenantID, in.SourceDocID, false)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, nil, apperr.Validation("source_doc_id does not exist")
			}
			return nil, nil, internal(err)
		}
		if !SourceAllowed(docType, source.DocType) {
			return nil, nil, apperr.Validation("source document type is not allowed for " + docType)
		}
		if !sourceUsable(source.Status) {
			return nil, nil, apperr.Validation("source document must be approved")
		}
		if source.PartnerID != in.PartnerID {
			return nil, nil, apperr.Validation("source document partner does not match")
		}
		if docType == DocTypeSalesDelivery && source.WarehouseID != in.WarehouseID {
			return nil, nil, apperr.Validation("delivery warehouse must match the sales order warehouse")
		}
		loaded, err := s.store.LoadLines(ctx, s.store.db, tenantID, source.ID)
		if err != nil {
			return nil, nil, internal(err)
		}
		for _, line := range loaded {
			sourceLines[line.ID] = SourceLine{
				ID: line.ID, ProductID: line.ProductID, SKUID: line.SKUID,
				UnitID: line.UnitID, Quantity: line.Quantity, BaseQuantity: line.BaseQuantity,
				UnitPrice: line.UnitPrice,
				Fulfilled: line.FulfilledQuantity, Returned: line.ReturnedQuantity,
			}
		}
		sourceDoc = source
	}
	if docType == DocTypeRetailReturn && sourceDoc != nil && sourceDoc.WarehouseID != in.WarehouseID {
		return nil, nil, apperr.Validation("retail return warehouse must match the source sale warehouse")
	}
	paymentMethod, err := resolvePaymentMethod(docType, in.PaymentMethod, sourceDoc)
	if err != nil {
		return nil, nil, err
	}
	// A retail return defaults to the account its source sale settled into.
	accountID := in.AccountID
	accountName := ""
	if docType == DocTypeRetailReturn && accountID == 0 && sourceDoc != nil {
		accountID = sourceDoc.AccountID
		accountName = sourceDoc.AccountName
	}

	doc := &Document{
		DocType:           docType,
		DocDate:           dateOnly(in.DocDate),
		PartnerID:         partnerID,
		PartnerName:       partnerName,
		WarehouseID:       in.WarehouseID,
		WarehouseName:     warehouse.Name,
		Status:            StatusDraft,
		FulfillmentStatus: FulfillmentNone,
		SourceDocID:       in.SourceDocID,
		PaymentMethod:     paymentMethod,
		AccountID:         accountID,
		AccountName:       accountName,
		Remark:            strings.TrimSpace(in.Remark),
		LogisticsCompany:  strings.TrimSpace(in.LogisticsCompany),
		LogisticsNo:       strings.TrimSpace(in.LogisticsNo),
		RecipientName:     strings.TrimSpace(in.RecipientName),
		RecipientPhone:    strings.TrimSpace(in.RecipientPhone),
		RecipientCompany:  strings.TrimSpace(in.RecipientCompany),
		RecipientAddress:  strings.TrimSpace(in.RecipientAddress),
		ShippingFee:       in.ShippingFee,
		TotalQty:          decimal.Zero,
		TotalAmount:       decimal.Zero,
		Discount:          decimal.Zero,
		Tax:               decimal.Zero,
		DebtAmount:        decimal.Zero,
	}
	if sourceDoc != nil {
		doc.SourceDocNo = sourceDoc.DocNo
	}
	// A sales delivery defaults the recipient to the customer's contact and
	// address; the user may override every field before saving.
	if docType == DocTypeSalesDelivery && partner != nil {
		if doc.RecipientName == "" {
			doc.RecipientName = derefString(partner.Contact)
		}
		if doc.RecipientName == "" {
			doc.RecipientName = partner.Name
		}
		if doc.RecipientPhone == "" {
			doc.RecipientPhone = derefString(partner.Phone)
		}
		if doc.RecipientCompany == "" {
			doc.RecipientCompany = partner.Name
		}
		if doc.RecipientAddress == "" {
			doc.RecipientAddress = derefString(partner.Address)
		}
	}

	requested := make(map[int64]decimal.Decimal)
	seenCounted := make(map[string]struct{})
	lines := make([]Line, 0, len(in.Lines))
	for i, raw := range in.Lines {
		lineNo := i + 1
		product, err := s.catalog.GetProduct(ctx, tenantID, raw.ProductID)
		if err != nil {
			return nil, nil, err
		}
		productID, err := parseIDString(product.ID)
		if err != nil {
			return nil, nil, internal(err)
		}
		if !product.Enabled {
			return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": product is disabled")
		}
		baseUnitID, err := parseIDString(product.BaseUnitID)
		if err != nil {
			return nil, nil, internal(err)
		}
		defaultSKU, err := parseIDString(product.DefaultSKUID)
		if err != nil || defaultSKU == 0 {
			return nil, nil, apperr.Validation("product has no default SKU")
		}
		skuID := defaultSKU
		if raw.SKUID != 0 && raw.SKUID != defaultSKU {
			return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": only the default SKU is supported")
		}

		unitID := raw.UnitID
		ratio := decimal.NewFromInt(1)
		unitName := product.BaseUnitName
		if unitID == 0 {
			unitID = baseUnitID
		} else if unitID != baseUnitID {
			found := false
			for _, conv := range product.UnitConversions {
				convUnitID, convErr := parseIDString(conv.UnitID)
				if convErr != nil || convUnitID != unitID {
					continue
				}
				ratio, err = dec.FromDB(conv.RatioToBase)
				if err != nil {
					return nil, nil, internal(err)
				}
				unitName = conv.UnitName
				found = true
				break
			}
			if !found {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": unit is not configured for the product")
			}
		}

		var (
			quantity  decimal.Decimal
			baseQty   decimal.Decimal
			unitPrice decimal.Decimal
			amount    decimal.Decimal
			counted   *decimal.Decimal
		)
		if spec.Counted {
			if raw.CountedQuantity == nil {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": counted_quantity is required")
			}
			value := *raw.CountedQuantity
			if err := ValidateCounted(value); err != nil {
				return nil, nil, apperr.Validation("counted_quantity must be >= 0").
					WithField("lines["+strconv.Itoa(i)+"].counted_quantity", "must be >= 0")
			}
			quantity = dec.Round(value, dec.ScaleQty)
			baseQty = dec.MulRounded(value, ratio, dec.ScaleQty)
			v := quantity
			counted = &v
			key := fmt.Sprintf("%d:%d", productID, skuID)
			if _, dup := seenCounted[key]; dup {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": duplicate product/SKU in a stocktake document")
			}
			seenCounted[key] = struct{}{}
		} else {
			effectivePrice := raw.UnitPrice
			if docType == DocTypeRetailReturn {
				// Refund at the original retail sale price. A caller may omit
				// the price to inherit it; a supplied price must match so a
				// return cannot be rung up at an arbitrary amount.
				if sourceLine, exists := sourceLines[raw.SourceLineID]; exists {
					if effectivePrice.IsZero() {
						effectivePrice = sourceLine.UnitPrice
					} else if !effectivePrice.Equal(sourceLine.UnitPrice) {
						return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) +
							": unit_price must match the source sale line")
					}
				}
			}
			baseQty, amount, err = ComputeLine(raw.Quantity, effectivePrice, ratio)
			if err != nil {
				return nil, nil, err
			}
			quantity = dec.Round(raw.Quantity, dec.ScaleQty)
			unitPrice = dec.Round(effectivePrice, dec.ScaleCost)
			if isRetailDocType(docType) && !unitPrice.IsPositive() {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": unit_price must be > 0")
			}
		}

		targetWarehouseID := raw.TargetWarehouseID
		targetWarehouseName := ""
		if spec.NextWarehouse {
			if targetWarehouseID <= 0 {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": target_warehouse_id is required")
			}
			if targetWarehouseID == in.WarehouseID {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": target warehouse must differ from the source warehouse")
			}
			target, err := s.catalog.GetWarehouse(ctx, tenantID, caps, targetWarehouseID)
			if err != nil {
				return nil, nil, err
			}
			if !target.Enabled {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": target warehouse is disabled")
			}
			if err := checkWarehouseScope(caps, spec.Resource, targetWarehouseID); err != nil {
				return nil, nil, err
			}
			targetWarehouseName = target.Name
		} else if targetWarehouseID != 0 {
			return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": target_warehouse_id is not allowed for " + docType)
		}

		if raw.SourceLineID != 0 {
			if sourceDoc == nil {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": source_line_id requires source_doc_id")
			}
			sourceLine, exists := sourceLines[raw.SourceLineID]
			if !exists {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": source_line_id does not belong to the source document")
			}
			if sourceLine.ProductID != productID {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": source line product does not match")
			}
			if sourceLine.SKUID != 0 && sourceLine.SKUID != skuID {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": source line SKU does not match")
			}
			requested[raw.SourceLineID] = requested[raw.SourceLineID].Add(baseQty)
		} else if sourceDoc != nil {
			return nil, nil, apperr.Validation("line " + strconv.Itoa(lineNo) + ": source_line_id is required when source_doc_id is set")
		}

		lines = append(lines, Line{
			LineNo:              lineNo,
			ProductID:           productID,
			ProductCode:         product.Code,
			ProductName:         product.Name,
			Spec:                derefString(product.Spec),
			SKUID:               skuID,
			UnitID:              unitID,
			UnitName:            unitName,
			Quantity:            quantity,
			BaseQuantity:        baseQty,
			UnitPrice:           unitPrice,
			Amount:              amount,
			WarehouseID:         in.WarehouseID,
			TargetWarehouseID:   targetWarehouseID,
			TargetWarehouseName: targetWarehouseName,
			BatchNo:             strings.TrimSpace(raw.BatchNo),
			Remark:              strings.TrimSpace(raw.Remark),
			SourceLineID:        raw.SourceLineID,
			CountedQuantity:     counted,
		})
		doc.TotalQty = doc.TotalQty.Add(baseQty)
		doc.TotalAmount = doc.TotalAmount.Add(amount)
	}

	if sourceDoc != nil {
		isReturn := docType == DocTypeSalesReturn || docType == DocTypePurchaseReturn ||
			docType == DocTypeRetailReturn
		for lineID, qty := range requested {
			sourceLine := sourceLines[lineID]
			already := sourceLine.Fulfilled
			if isReturn {
				already = sourceLine.Returned
			}
			if err := ValidateSourceQuantity(sourceLine.BaseQuantity, already, qty); err != nil {
				return nil, nil, err
			}
		}
	}

	doc.TotalQty = dec.Round(doc.TotalQty, dec.ScaleQty)
	doc.TotalAmount = dec.Round(doc.TotalAmount, dec.ScaleAmount)
	return doc, lines, nil
}

// applyPeopleDefaults fills the salesperson/handler with the creating user
// when the caller omitted them and the document type has a default.
func applyPeopleDefaults(doc *Document, actorID int64) {
	if doc.SalespersonID == nil && DefaultsSalesperson(doc.DocType) {
		id := actorID
		doc.SalespersonID = &id
	}
	if doc.HandlerID == nil && HasOutboundEffect(doc.DocType) {
		id := actorID
		doc.HandlerID = &id
	}
}

// validatePeople checks optional salesperson/handler ids against the identity
// directory. A nil directory skips validation.
func (s *Service) validatePeople(ctx context.Context, tenantID int64, in DocumentInput) error {
	if s.users == nil {
		return nil
	}
	if in.SalespersonID != nil {
		ok, err := s.users.ActiveUser(ctx, tenantID, *in.SalespersonID)
		if err != nil {
			return internal(err)
		}
		if !ok {
			return apperr.Validation("salesperson_id does not reference an active user").
				WithField("salesperson_id", "not an active user")
		}
	}
	if in.HandlerID != nil {
		ok, err := s.users.ActiveUser(ctx, tenantID, *in.HandlerID)
		if err != nil {
			return internal(err)
		}
		if !ok {
			return apperr.Validation("handler_id does not reference an active user").
				WithField("handler_id", "not an active user")
		}
	}
	return nil
}

func ensureDocScope(caps *authx.Capabilities, doc *Document) error {
	resource := PolicyResourceFor(doc.DocType)
	warehouseIDs, wRestricted := scope.WarehouseIDs(caps, resource)
	if !scope.Contains(warehouseIDs, wRestricted, doc.WarehouseID) {
		return apperr.NotFound("document not found")
	}
	if doc.PartnerID != 0 {
		partnerIDs, pRestricted := scope.PartnerIDs(caps, resource)
		if !scope.Contains(partnerIDs, pRestricted, doc.PartnerID) {
			return apperr.NotFound("document not found")
		}
	}
	return nil
}

func checkWarehouseScope(caps *authx.Capabilities, resource string, id int64) error {
	ids, restricted := scope.WarehouseIDs(caps, resource)
	if !scope.Contains(ids, restricted, id) {
		return apperr.NotFound("warehouse not found")
	}
	return nil
}

func checkPartnerScope(caps *authx.Capabilities, resource string, id int64) error {
	ids, restricted := scope.PartnerIDs(caps, resource)
	if !scope.Contains(ids, restricted, id) {
		return apperr.NotFound("partner not found")
	}
	return nil
}

func validPartnerType(kind, actual string) error {
	switch kind {
	case partnerCustomer:
		if actual != masterdata.PartnerCustomer && actual != masterdata.PartnerBoth {
			return apperr.Validation("partner must be a CUSTOMER or BOTH")
		}
	case partnerSupplier:
		if actual != masterdata.PartnerSupplier && actual != masterdata.PartnerBoth {
			return apperr.Validation("partner must be a SUPPLIER or BOTH")
		}
	}
	return nil
}

func sourceUsable(status string) bool {
	switch status {
	case StatusApproved, "COMPLETED", "PARTIALLY_COMPLETED":
		return true
	default:
		return false
	}
}
