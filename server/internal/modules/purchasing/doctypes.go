package purchasing

import "strings"

// Inventory effects used by docSpec.
const (
	EffectIn   = "IN"
	EffectOut  = "OUT"
	EffectBoth = "BOTH"
	EffectNone = "NONE"
)

// Partner kinds accepted by a document type.
const (
	partnerCustomer = "CUSTOMER"
	partnerSupplier = "SUPPLIER"
)

// docSpec is the server-side behaviour of one document type. The client-facing
// definition lives in internal/meta/document_types.go.
type docSpec struct {
	Code        string
	Resource    string
	Prefix      string
	Effect      string
	PartnerKind string
	// SourceTypes lists the upstream document types this type may reference.
	// Empty means source_doc_id is not supported.
	SourceTypes []string
	// NextWarehouse means every line must carry target_warehouse_id.
	NextWarehouse bool
	// Counted means every line carries an absolute counted quantity.
	Counted bool
}

var docSpecs = map[string]docSpec{
	DocTypePurchaseReceipt: {
		Code: DocTypePurchaseReceipt, Resource: PolicyResource, Prefix: "CG",
		Effect: EffectIn, PartnerKind: partnerSupplier,
	},
	DocTypePurchaseReturn: {
		Code: DocTypePurchaseReturn, Resource: "purchasing.purchase_return", Prefix: "CGTH",
		Effect: EffectOut, PartnerKind: partnerSupplier,
		SourceTypes: []string{DocTypePurchaseReceipt},
	},
	DocTypeSalesOrder: {
		Code: DocTypeSalesOrder, Resource: "sales.sales_order", Prefix: "XS",
		Effect: EffectNone, PartnerKind: partnerCustomer,
	},
	DocTypeSalesDelivery: {
		Code: DocTypeSalesDelivery, Resource: "sales.sales_delivery", Prefix: "XSCK",
		Effect: EffectOut, PartnerKind: partnerCustomer,
		SourceTypes: []string{DocTypeSalesOrder},
	},
	DocTypeSalesReturn: {
		Code: DocTypeSalesReturn, Resource: "sales.sales_return", Prefix: "XSTH",
		Effect: EffectIn, PartnerKind: partnerCustomer,
		SourceTypes: []string{DocTypeSalesDelivery},
	},
	DocTypeTransfer: {
		Code: DocTypeTransfer, Resource: "inventory.transfer", Prefix: "DB",
		Effect: EffectBoth, NextWarehouse: true,
	},
	DocTypeStocktakeEntry: {
		Code: DocTypeStocktakeEntry, Resource: "inventory.stocktake", Prefix: "PD",
		Effect: EffectNone, Counted: true,
	},
	DocTypeStocktakeAdjust: {
		Code: DocTypeStocktakeAdjust, Resource: "inventory.stocktake", Prefix: "PDTZ",
		Effect: EffectBoth, Counted: true,
	},
	DocTypeOtherIn: {
		Code: DocTypeOtherIn, Resource: "inventory.other_in", Prefix: "QTRK",
		Effect: EffectIn,
	},
	DocTypeOtherOut: {
		Code: DocTypeOtherOut, Resource: "inventory.other_out", Prefix: "QTCK",
		Effect: EffectOut,
	},
	DocTypeRetailSale: {
		Code: DocTypeRetailSale, Resource: "sales.retail_sale", Prefix: "LS",
		Effect: EffectOut,
	},
	DocTypeRetailReturn: {
		Code: DocTypeRetailReturn, Resource: "sales.retail_return", Prefix: "LSTH",
		Effect:      EffectIn,
		SourceTypes: []string{DocTypeRetailSale},
	},
}

// docTypeOrder is a stable iteration order.
var docTypeOrder = []string{
	DocTypePurchaseReceipt, DocTypePurchaseReturn,
	DocTypeSalesOrder, DocTypeSalesDelivery, DocTypeSalesReturn,
	DocTypeTransfer, DocTypeStocktakeEntry, DocTypeStocktakeAdjust,
	DocTypeOtherIn, DocTypeOtherOut,
	DocTypeRetailSale, DocTypeRetailReturn,
}

// normalizeDocType upper-cases and trims a client-supplied doc type.
func normalizeDocType(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// LookupSpec returns the behaviour for a document type.
func LookupSpec(docType string) (docSpec, bool) {
	spec, ok := docSpecs[normalizeDocType(docType)]
	return spec, ok
}

// SupportedDocType reports whether the service implements docType.
func SupportedDocType(docType string) bool {
	_, ok := LookupSpec(docType)
	return ok
}

// PolicyResourceFor returns the field/data policy resource of a document type.
func PolicyResourceFor(docType string) string {
	if spec, ok := LookupSpec(docType); ok {
		return spec.Resource
	}
	return PolicyResource
}

// DocPrefix returns the document-number prefix.
func DocPrefix(docType string) string {
	if spec, ok := LookupSpec(docType); ok {
		return spec.Prefix
	}
	return "CG"
}

// PermissionFor returns the permission code for one action of a document type.
func PermissionFor(docType, action string) (string, bool) {
	spec, ok := LookupSpec(docType)
	if !ok {
		return "", false
	}
	return spec.Resource + "." + action, true
}

// DefaultsSalesperson reports whether a document type is sales-family, so a
// missing salesperson defaults to the creating user. Sales-family types share
// the "sales." permission resource prefix.
func DefaultsSalesperson(docType string) bool {
	spec, ok := LookupSpec(docType)
	return ok && strings.HasPrefix(spec.Resource, "sales.")
}

// HasOutboundEffect reports whether approving the type moves stock out of a
// warehouse (directly or as the source leg of a transfer/stocktake).
func HasOutboundEffect(docType string) bool {
	spec, ok := LookupSpec(docType)
	if !ok {
		return false
	}
	return spec.Effect == EffectOut || spec.Effect == EffectBoth
}

// SourceAllowed reports whether sourceType may feed docType.
func SourceAllowed(docType, sourceType string) bool {
	spec, ok := LookupSpec(docType)
	if !ok {
		return false
	}
	for _, allowed := range spec.SourceTypes {
		if allowed == normalizeDocType(sourceType) {
			return true
		}
	}
	return false
}
