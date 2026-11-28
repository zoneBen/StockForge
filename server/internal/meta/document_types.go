// Package meta owns the document-type registry and permission catalog used by
// both the server and the metadata-driven clients (docs/08 §6.4).
package meta

import "strings"

// FieldDef describes one editable header or line field.
type FieldDef struct {
	Key         string      `json:"key"`
	Label       string      `json:"label"`
	Type        string      `json:"type"`
	Required    bool        `json:"required,omitempty"`
	MaxLength   int         `json:"max_length,omitempty"`
	Min         string      `json:"min,omitempty"`
	DependsOn   string      `json:"depends_on,omitempty"`
	FieldPolicy string      `json:"field_policy,omitempty"`
	Computed    string      `json:"computed,omitempty"`
	VisibleWhen string      `json:"visible_when,omitempty"`
	PartnerType string      `json:"partner_type,omitempty"`
	Options     []OptionDef `json:"options,omitempty"`
}

// OptionDef is one choice of a select field.
type OptionDef struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// PrintInfo binds a document type to a print template type.
type PrintInfo struct {
	TemplateDocType string `json:"template_doc_type"`
}

// DocumentType is the full editor definition returned to clients.
type DocumentType struct {
	SchemaVersion   int               `json:"schema_version"`
	DocType         string            `json:"doc_type"`
	Name            string            `json:"name"`
	InventoryEffect string            `json:"inventory_effect"` // IN / OUT / BOTH / NONE
	Permissions     map[string]string `json:"permissions"`
	HeaderFields    []FieldDef        `json:"header_fields"`
	LineFields      []FieldDef        `json:"line_fields"`
	CustomFields    []FieldDef        `json:"custom_fields"`
	Actions         []string          `json:"actions"`
	Print           PrintInfo         `json:"print"`
	Defaults        map[string]string `json:"defaults,omitempty"`
}

// SchemaVersion is the current document metadata schema version.
const SchemaVersion = 1

var defaultActions = []string{"save_draft", "submit", "approve", "unapprove", "void", "print"}

var registry = map[string]DocumentType{
	"PURCHASE_RECEIPT": purchaseReceipt(),
	"PURCHASE_RETURN":  purchaseReturn(),
	"SALES_ORDER":      salesOrder(),
	"SALES_DELIVERY":   salesDelivery(),
	"SALES_RETURN":     salesReturn(),
	"TRANSFER":         transfer(),
	"STOCKTAKE_ENTRY":  stocktakeEntry(),
	"STOCKTAKE_ADJUST": stocktakeAdjust(),
	"OTHER_IN":         otherIn(),
	"OTHER_OUT":        otherOut(),
	"RETAIL_SALE":      retailSale(),
	"RETAIL_RETURN":    retailReturn(),
}

// order controls list output.
var order = []string{
	"PURCHASE_RECEIPT", "PURCHASE_RETURN",
	"SALES_ORDER", "SALES_DELIVERY", "SALES_RETURN",
	"TRANSFER", "STOCKTAKE_ENTRY", "STOCKTAKE_ADJUST",
	"OTHER_IN", "OTHER_OUT",
	"RETAIL_SALE", "RETAIL_RETURN",
}

// List returns all document types in stable order.
func List() []DocumentType {
	out := make([]DocumentType, 0, len(order))
	for _, code := range order {
		out = append(out, clone(registry[code]))
	}
	return out
}

// Get returns one document type, or false when unknown.
func Get(docType string) (DocumentType, bool) {
	dt, ok := registry[strings.ToUpper(strings.TrimSpace(docType))]
	if !ok {
		return DocumentType{}, false
	}
	return clone(dt), true
}

// PolicyResource derives the field/data policy resource key from a document
// type, e.g. purchasing.purchase_receipt.
func PolicyResource(dt DocumentType) string {
	view := dt.Permissions["view"]
	return strings.TrimSuffix(view, ".view")
}

// PermissionCodes returns the stable view/create/edit/approve/void codes of a
// document type. It returns nil for an unknown type.
func PermissionCodes(docType string) map[string]string {
	dt, ok := Get(docType)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(dt.Permissions))
	for action, code := range dt.Permissions {
		out[action] = code
	}
	return out
}

func clone(in DocumentType) DocumentType {
	out := in
	out.Permissions = copyMap(in.Permissions)
	out.Defaults = copyMap(in.Defaults)
	out.HeaderFields = append([]FieldDef(nil), in.HeaderFields...)
	out.LineFields = append([]FieldDef(nil), in.LineFields...)
	out.CustomFields = append([]FieldDef(nil), in.CustomFields...)
	out.Actions = append([]string(nil), in.Actions...)
	return out
}

func copyMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func actionPerms(resource string) map[string]string {
	return map[string]string{
		"view":    resource + ".view",
		"create":  resource + ".create",
		"edit":    resource + ".edit",
		"approve": resource + ".approve",
		"void":    resource + ".void",
	}
}

func header(docDateLabel string, partner *FieldDef, warehouseLabel string, source bool) []FieldDef {
	fields := []FieldDef{{Key: "doc_date", Label: docDateLabel, Type: "date", Required: true}}
	if partner != nil {
		fields = append(fields, *partner)
	}
	fields = append(fields, FieldDef{Key: "warehouse_id", Label: warehouseLabel, Type: "warehouse", Required: true})
	if source {
		fields = append(fields, FieldDef{Key: "source_doc_id", Label: "源单", Type: "document"})
	}
	fields = append(fields, FieldDef{Key: "remark", Label: "备注", Type: "text", MaxLength: 1000})
	return fields
}

func productLine() []FieldDef {
	return []FieldDef{
		{Key: "product_id", Label: "商品", Type: "product", Required: true},
		{Key: "sku_id", Label: "SKU", Type: "sku", DependsOn: "product_id"},
		{Key: "quantity", Label: "数量", Type: "decimal", Required: true, Min: "0.000001"},
		{Key: "unit_id", Label: "单位", Type: "unit", DependsOn: "product_id"},
	}
}

func pricedLine(pricePolicy string, source bool) []FieldDef {
	fields := productLine()
	fields = append(fields,
		FieldDef{Key: "unit_price", Label: "单价", Type: "decimal", FieldPolicy: pricePolicy},
		FieldDef{Key: "amount", Label: "金额", Type: "decimal", Computed: "quantity*unit_price"},
	)
	if source {
		fields = append(fields, FieldDef{Key: "source_line_id", Label: "源单行", Type: "document_line", DependsOn: "source_doc_id"})
	}
	fields = append(fields, FieldDef{Key: "batch_no", Label: "批次", Type: "batch", VisibleWhen: "product.track_batch"})
	return fields
}

func countedLine() []FieldDef {
	return []FieldDef{
		{Key: "product_id", Label: "商品", Type: "product", Required: true},
		{Key: "sku_id", Label: "SKU", Type: "sku", DependsOn: "product_id"},
		{Key: "counted_quantity", Label: "实盘数量", Type: "decimal", Required: true, Min: "0"},
		{Key: "unit_id", Label: "单位", Type: "unit", DependsOn: "product_id"},
		{Key: "batch_no", Label: "批次", Type: "batch", VisibleWhen: "product.track_batch"},
	}
}

func baseDoc(code, name, effect, resource string, headerFields, lineFields []FieldDef) DocumentType {
	return DocumentType{
		SchemaVersion:   SchemaVersion,
		DocType:         code,
		Name:            name,
		InventoryEffect: effect,
		Permissions:     actionPerms(resource),
		HeaderFields:    headerFields,
		LineFields:      lineFields,
		CustomFields:    []FieldDef{},
		Actions:         append([]string(nil), defaultActions...),
		Print:           PrintInfo{TemplateDocType: code},
		Defaults:        map[string]string{"warehouse_id": "1"},
	}
}

func purchaseReceipt() DocumentType {
	return baseDoc("PURCHASE_RECEIPT", "采购入库", "IN", "purchasing.purchase_receipt",
		header("单据日期", &FieldDef{Key: "partner_id", Label: "供应商", Type: "partner", PartnerType: "SUPPLIER", Required: true}, "仓库", false),
		pricedLine("purchase_price", false),
	)
}

func purchaseReturn() DocumentType {
	return baseDoc("PURCHASE_RETURN", "采购退货", "OUT", "purchasing.purchase_return",
		header("单据日期", &FieldDef{Key: "partner_id", Label: "供应商", Type: "partner", PartnerType: "SUPPLIER", Required: true}, "仓库", true),
		pricedLine("purchase_price", true),
	)
}

func salesOrder() DocumentType {
	return baseDoc("SALES_ORDER", "销售订单", "NONE", "sales.sales_order",
		header("单据日期", &FieldDef{Key: "partner_id", Label: "客户", Type: "partner", PartnerType: "CUSTOMER", Required: true}, "仓库", false),
		pricedLine("sale_price", false),
	)
}

func salesDelivery() DocumentType {
	return baseDoc("SALES_DELIVERY", "销售出库", "OUT", "sales.sales_delivery",
		header("单据日期", &FieldDef{Key: "partner_id", Label: "客户", Type: "partner", PartnerType: "CUSTOMER", Required: true}, "仓库", true),
		pricedLine("sale_price", true),
	)
}

func salesReturn() DocumentType {
	return baseDoc("SALES_RETURN", "销售退货", "IN", "sales.sales_return",
		header("单据日期", &FieldDef{Key: "partner_id", Label: "客户", Type: "partner", PartnerType: "CUSTOMER", Required: true}, "仓库", true),
		pricedLine("sale_price", true),
	)
}

func transfer() DocumentType {
	lines := productLine()
	lines = append(lines,
		FieldDef{Key: "target_warehouse_id", Label: "调入仓库", Type: "warehouse", Required: true},
		FieldDef{Key: "batch_no", Label: "批次", Type: "batch", VisibleWhen: "product.track_batch"},
	)
	return baseDoc("TRANSFER", "调拨单", "BOTH", "inventory.transfer",
		header("单据日期", nil, "调出仓库", false),
		lines,
	)
}

func stocktakeEntry() DocumentType {
	return baseDoc("STOCKTAKE_ENTRY", "盘点录入", "NONE", "inventory.stocktake",
		header("盘点日期", nil, "仓库", false),
		countedLine(),
	)
}

func stocktakeAdjust() DocumentType {
	return baseDoc("STOCKTAKE_ADJUST", "盘点复盘", "BOTH", "inventory.stocktake",
		header("盘点日期", nil, "仓库", false),
		countedLine(),
	)
}

func otherIn() DocumentType {
	return baseDoc("OTHER_IN", "其他入库", "IN", "inventory.other_in",
		header("单据日期", nil, "仓库", false),
		pricedLine("cost_price", false),
	)
}

func otherOut() DocumentType {
	return baseDoc("OTHER_OUT", "其他出库", "OUT", "inventory.other_out",
		header("单据日期", nil, "仓库", false),
		pricedLine("cost_price", false),
	)
}

func paymentMethodField(required bool) FieldDef {
	return FieldDef{
		Key:      "payment_method",
		Label:    "支付方式",
		Type:     "select",
		Required: required,
		Options: []OptionDef{
			{Value: "CASH", Label: "现金"},
			{Value: "WECHAT", Label: "微信"},
			{Value: "ALIPAY", Label: "支付宝"},
			{Value: "BANK", Label: "银行"},
		},
	}
}

// retailHeader renders a store counter document. Retail documents never carry
// a partner; returns reference the original retail sale through source_doc_id.
func retailHeader(source bool) []FieldDef {
	fields := []FieldDef{
		{Key: "doc_date", Label: "单据日期", Type: "date", Required: true},
		{Key: "warehouse_id", Label: "仓库", Type: "warehouse", Required: true},
		paymentMethodField(!source),
	}
	if source {
		fields = append(fields, FieldDef{Key: "source_doc_id", Label: "源零售单", Type: "document"})
	}
	fields = append(fields, FieldDef{Key: "remark", Label: "备注", Type: "text", MaxLength: 1000})
	return fields
}

// retailLine is the priced line with a mandatory positive retail price. The
// sale price field policy still lets an operator mask prices for non-retail
// roles; the seeded warehouse role deliberately has no retail mask so store
// staff can operate the counter.
func retailLine(source bool) []FieldDef {
	fields := pricedLine("sale_price", source)
	for i := range fields {
		if fields[i].Key == "unit_price" {
			fields[i].Required = true
			fields[i].Min = "0.000001"
		}
	}
	return fields
}

func retailSale() DocumentType {
	dt := baseDoc("RETAIL_SALE", "零售出库", "OUT", "sales.retail_sale",
		retailHeader(false),
		retailLine(false),
	)
	dt.Defaults["payment_method"] = "CASH"
	return dt
}

func retailReturn() DocumentType {
	return baseDoc("RETAIL_RETURN", "零售退货", "IN", "sales.retail_return",
		retailHeader(true),
		retailLine(true),
	)
}
