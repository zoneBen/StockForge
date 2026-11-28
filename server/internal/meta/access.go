package meta

// AccessCatalog is the metadata used by the role editor: the permission tree,
// data-scope resources and maskable fields.
type AccessCatalog struct {
	Permissions []Permission     `json:"permissions"`
	Resources   []AccessResource `json:"resources"`
	ScopeTypes  []string         `json:"scope_types"`
	FieldAccess []string         `json:"field_access"`
}

// AccessResource is one data-scope / field-policy resource.
type AccessResource struct {
	Resource string        `json:"resource"`
	Label    string        `json:"label"`
	Fields   []AccessField `json:"fields"`
}

// AccessField is one maskable field under a resource.
type AccessField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func fields(keys ...string) []AccessField {
	labels := map[string]string{
		"purchase_price":  "采购价",
		"retail_price":    "零售价",
		"wholesale_price": "批发价",
		"min_price":       "最低价",
		"avg_cost":        "移动平均成本",
		"stock_amount":    "库存金额",
		"unit_cost":       "单位成本",
		"unit_price":      "单价",
		"amount":          "金额",
		"total_amount":    "总额",
		"discount_amount": "折扣",
		"tax_amount":      "税额",
		"debt_amount":     "未结金额",
		"paid_amount":     "已收付金额",
		"material_cost":   "材料成本",
		"operation_cost":  "工序成本",
		"total_cost":      "总成本",
		"issued_amount":   "已领料金额",
		"cost":            "成本",
		"cost_rate":       "成本率",
		"gross_profit":    "毛利",
		"balance":         "账户余额",
		"initial_amount":  "期初余额",
		"credit_limit":    "信用额度",
	}
	out := make([]AccessField, 0, len(keys))
	for _, key := range keys {
		label := labels[key]
		if label == "" {
			label = key
		}
		out = append(out, AccessField{Key: key, Label: label})
	}
	return out
}

// AccessCatalogData returns the static role-editor catalog. It mirrors the
// resources consulted by scope.WarehouseIDs / PartnerIDs / AccountIDs and the
// policy.Projector field keys.
func AccessCatalogData() AccessCatalog {
	priceFields := fields("unit_price", "amount", "total_amount", "discount_amount", "tax_amount", "debt_amount", "paid_amount")
	costFields := fields("avg_cost", "stock_amount", "unit_cost", "amount")
	return AccessCatalog{
		Permissions: Catalog(),
		ScopeTypes:  []string{"ALL", "CUSTOM"},
		FieldAccess: []string{"VISIBLE", "MASKED", "HIDDEN"},
		Resources: []AccessResource{
			{Resource: "masterdata.product", Label: "商品", Fields: fields("purchase_price", "retail_price", "wholesale_price", "min_price")},
			{Resource: "masterdata.partner", Label: "客户/供应商", Fields: fields("credit_limit")},
			{Resource: "masterdata.warehouse", Label: "仓库", Fields: nil},
			{Resource: "inventory.stock", Label: "库存", Fields: costFields},
			{Resource: "inventory.ledger", Label: "库存流水", Fields: fields("unit_cost", "amount")},
			{Resource: "purchasing.purchase_receipt", Label: "采购入库", Fields: priceFields},
			{Resource: "purchasing.purchase_return", Label: "采购退货", Fields: priceFields},
			{Resource: "sales.sales_order", Label: "销售订单", Fields: priceFields},
			{Resource: "sales.sales_delivery", Label: "销售出库", Fields: priceFields},
			{Resource: "sales.sales_return", Label: "销售退货", Fields: priceFields},
			{Resource: "sales.retail_sale", Label: "零售销售", Fields: priceFields},
			{Resource: "sales.retail_return", Label: "零售退货", Fields: priceFields},
			{Resource: "inventory.transfer", Label: "调拨", Fields: priceFields},
			{Resource: "inventory.stocktake", Label: "盘点", Fields: priceFields},
			{Resource: "inventory.other_in", Label: "其他入库", Fields: priceFields},
			{Resource: "inventory.other_out", Label: "其他出库", Fields: priceFields},
			{Resource: "manufacturing.bom", Label: "BOM", Fields: fields("cost", "cost_rate")},
			{Resource: "manufacturing.work_order", Label: "工作单", Fields: fields("material_cost", "operation_cost", "total_cost", "issued_amount", "cost")},
			{Resource: "finance.payment", Label: "收付款", Fields: fields("amount")},
			{Resource: "finance.account", Label: "资金账户", Fields: fields("balance", "initial_amount")},
			{Resource: "finance.ar_ap", Label: "应收应付", Fields: fields("total_amount", "paid_amount", "debt_amount")},
			{Resource: "sales.partner_price", Label: "客户专属价", Fields: fields("price")},
		},
	}
}

// AccessResourceByCode reports whether resource is part of the catalog.
func AccessResourceByCode(code string) (AccessResource, bool) {
	for _, item := range AccessCatalogData().Resources {
		if item.Resource == code {
			return item, true
		}
	}
	return AccessResource{}, false
}
