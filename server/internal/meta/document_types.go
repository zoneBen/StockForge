// Package meta owns the document-type registry and permission catalog used by
// both the server and the metadata-driven clients (docs/08 §6.4).
package meta

import "strings"

// FieldDef describes one editable header or line field.
type FieldDef struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Required    bool   `json:"required,omitempty"`
	MaxLength   int    `json:"max_length,omitempty"`
	Min         string `json:"min,omitempty"`
	DependsOn   string `json:"depends_on,omitempty"`
	FieldPolicy string `json:"field_policy,omitempty"`
	Computed    string `json:"computed,omitempty"`
	VisibleWhen string `json:"visible_when,omitempty"`
	PartnerType string `json:"partner_type,omitempty"`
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
	InventoryEffect string            `json:"inventory_effect"` // IN / OUT / NONE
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
	"SALES_DELIVERY":   salesDelivery(),
	"OTHER_IN":         otherIn(),
	"OTHER_OUT":        otherOut(),
}

// order controls list output.
var order = []string{"PURCHASE_RECEIPT", "SALES_DELIVERY", "OTHER_IN", "OTHER_OUT"}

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

func purchaseReceipt() DocumentType {
	return DocumentType{
		SchemaVersion:   SchemaVersion,
		DocType:         "PURCHASE_RECEIPT",
		Name:            "采购入库",
		InventoryEffect: "IN",
		Permissions: map[string]string{
			"view":    "purchasing.purchase_receipt.view",
			"create":  "purchasing.purchase_receipt.create",
			"edit":    "purchasing.purchase_receipt.edit",
			"approve": "purchasing.purchase_receipt.approve",
			"void":    "purchasing.purchase_receipt.void",
		},
		HeaderFields: []FieldDef{
			{Key: "doc_date", Label: "单据日期", Type: "date", Required: true},
			{Key: "partner_id", Label: "供应商", Type: "partner", PartnerType: "SUPPLIER", Required: true},
			{Key: "warehouse_id", Label: "仓库", Type: "warehouse", Required: true},
			{Key: "remark", Label: "备注", Type: "text", MaxLength: 1000},
		},
		LineFields: []FieldDef{
			{Key: "product_id", Label: "商品", Type: "product", Required: true},
			{Key: "sku_id", Label: "SKU", Type: "sku", DependsOn: "product_id"},
			{Key: "quantity", Label: "数量", Type: "decimal", Required: true, Min: "0.000001"},
			{Key: "unit_id", Label: "单位", Type: "unit", DependsOn: "product_id"},
			{Key: "unit_price", Label: "单价", Type: "decimal", FieldPolicy: "purchase_price"},
			{Key: "amount", Label: "金额", Type: "decimal", Computed: "quantity*unit_price"},
			{Key: "batch_no", Label: "批次", Type: "batch", VisibleWhen: "product.track_batch"},
		},
		CustomFields: []FieldDef{},
		Actions:      append([]string(nil), defaultActions...),
		Print:        PrintInfo{TemplateDocType: "PURCHASE_RECEIPT"},
		Defaults:     map[string]string{"warehouse_id": "1"},
	}
}

func salesDelivery() DocumentType {
	return DocumentType{
		SchemaVersion:   SchemaVersion,
		DocType:         "SALES_DELIVERY",
		Name:            "销售出库",
		InventoryEffect: "OUT",
		Permissions: map[string]string{
			"view":    "sales.sales_delivery.view",
			"create":  "sales.sales_delivery.create",
			"edit":    "sales.sales_delivery.edit",
			"approve": "sales.sales_delivery.approve",
			"void":    "sales.sales_delivery.void",
		},
		HeaderFields: []FieldDef{
			{Key: "doc_date", Label: "单据日期", Type: "date", Required: true},
			{Key: "partner_id", Label: "客户", Type: "partner", PartnerType: "CUSTOMER", Required: true},
			{Key: "warehouse_id", Label: "仓库", Type: "warehouse", Required: true},
			{Key: "remark", Label: "备注", Type: "text", MaxLength: 1000},
		},
		LineFields: []FieldDef{
			{Key: "product_id", Label: "商品", Type: "product", Required: true},
			{Key: "sku_id", Label: "SKU", Type: "sku", DependsOn: "product_id"},
			{Key: "quantity", Label: "数量", Type: "decimal", Required: true, Min: "0.000001"},
			{Key: "unit_id", Label: "单位", Type: "unit", DependsOn: "product_id"},
			{Key: "unit_price", Label: "单价", Type: "decimal", FieldPolicy: "sale_price"},
			{Key: "amount", Label: "金额", Type: "decimal", Computed: "quantity*unit_price"},
			{Key: "batch_no", Label: "批次", Type: "batch", VisibleWhen: "product.track_batch"},
		},
		CustomFields: []FieldDef{},
		Actions:      append([]string(nil), defaultActions...),
		Print:        PrintInfo{TemplateDocType: "SALES_DELIVERY"},
		Defaults:     map[string]string{"warehouse_id": "1"},
	}
}

func otherIn() DocumentType {
	return DocumentType{
		SchemaVersion:   SchemaVersion,
		DocType:         "OTHER_IN",
		Name:            "其他入库",
		InventoryEffect: "IN",
		Permissions: map[string]string{
			"view":    "inventory.other_in.view",
			"create":  "inventory.other_in.create",
			"edit":    "inventory.other_in.edit",
			"approve": "inventory.other_in.approve",
			"void":    "inventory.other_in.void",
		},
		HeaderFields: []FieldDef{
			{Key: "doc_date", Label: "单据日期", Type: "date", Required: true},
			{Key: "warehouse_id", Label: "仓库", Type: "warehouse", Required: true},
			{Key: "reason", Label: "入库原因", Type: "select", Required: true},
			{Key: "remark", Label: "备注", Type: "text", MaxLength: 1000},
		},
		LineFields: []FieldDef{
			{Key: "product_id", Label: "商品", Type: "product", Required: true},
			{Key: "sku_id", Label: "SKU", Type: "sku", DependsOn: "product_id"},
			{Key: "quantity", Label: "数量", Type: "decimal", Required: true, Min: "0.000001"},
			{Key: "unit_id", Label: "单位", Type: "unit", DependsOn: "product_id"},
			{Key: "unit_cost", Label: "成本", Type: "decimal", FieldPolicy: "cost_price"},
			{Key: "amount", Label: "金额", Type: "decimal", Computed: "quantity*unit_cost"},
			{Key: "batch_no", Label: "批次", Type: "batch", VisibleWhen: "product.track_batch"},
		},
		CustomFields: []FieldDef{},
		Actions:      append([]string(nil), defaultActions...),
		Print:        PrintInfo{TemplateDocType: "OTHER_IN"},
		Defaults:     map[string]string{"warehouse_id": "1"},
	}
}

func otherOut() DocumentType {
	return DocumentType{
		SchemaVersion:   SchemaVersion,
		DocType:         "OTHER_OUT",
		Name:            "其他出库",
		InventoryEffect: "OUT",
		Permissions: map[string]string{
			"view":    "inventory.other_out.view",
			"create":  "inventory.other_out.create",
			"edit":    "inventory.other_out.edit",
			"approve": "inventory.other_out.approve",
			"void":    "inventory.other_out.void",
		},
		HeaderFields: []FieldDef{
			{Key: "doc_date", Label: "单据日期", Type: "date", Required: true},
			{Key: "warehouse_id", Label: "仓库", Type: "warehouse", Required: true},
			{Key: "reason", Label: "出库原因", Type: "select", Required: true},
			{Key: "remark", Label: "备注", Type: "text", MaxLength: 1000},
		},
		LineFields: []FieldDef{
			{Key: "product_id", Label: "商品", Type: "product", Required: true},
			{Key: "sku_id", Label: "SKU", Type: "sku", DependsOn: "product_id"},
			{Key: "quantity", Label: "数量", Type: "decimal", Required: true, Min: "0.000001"},
			{Key: "unit_id", Label: "单位", Type: "unit", DependsOn: "product_id"},
			{Key: "unit_cost", Label: "成本", Type: "decimal", FieldPolicy: "cost_price"},
			{Key: "amount", Label: "金额", Type: "decimal", Computed: "quantity*unit_cost"},
			{Key: "batch_no", Label: "批次", Type: "batch", VisibleWhen: "product.track_batch"},
		},
		CustomFields: []FieldDef{},
		Actions:      append([]string(nil), defaultActions...),
		Print:        PrintInfo{TemplateDocType: "OTHER_OUT"},
		Defaults:     map[string]string{"warehouse_id": "1"},
	}
}
