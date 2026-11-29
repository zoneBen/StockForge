package identity

import "stockforge/server/internal/meta"

// Built-in role codes seeded on every startup. System roles are read-only in
// the role editor; create a copy to adjust permissions.
const (
	ManagerRoleCode    = "manager"
	SalesRoleCode      = "sales"
	PurchasingRoleCode = "purchasing"
	FinanceRoleCode    = "finance"
	ProductionRoleCode = "production"
	CashierRoleCode    = "cashier"
)

type builtinRole struct {
	Code        string
	Name        string
	Description string
	Permissions []string
	FieldMask   string // none / costs / full
}

func warehousePermissions() []string {
	return []string{
		"meta.document_type.view", "meta.enums.view",
		"masterdata.product.view", "masterdata.partner.view",
		"masterdata.warehouse.view", "masterdata.unit.view", "masterdata.category.view",
		"purchasing.purchase_receipt.view", "purchasing.purchase_receipt.create", "purchasing.purchase_receipt.edit",
		"purchasing.purchase_return.view",
		"sales.sales_order.view", "sales.sales_delivery.view",
		"sales.sales_delivery.create", "sales.sales_delivery.edit",
		"sales.sales_return.view", "sales.sales_return.create", "sales.sales_return.edit",
		"sales.retail_sale.view", "sales.retail_sale.create", "sales.retail_sale.edit", "sales.retail_sale.approve",
		"sales.retail_return.view", "sales.retail_return.create", "sales.retail_return.edit", "sales.retail_return.approve",
		"inventory.stock.view", "inventory.ledger.view",
		"inventory.transfer.view", "inventory.transfer.create", "inventory.transfer.edit",
		"inventory.stocktake.view", "inventory.stocktake.create", "inventory.stocktake.edit",
		"printing.template.view", "printing.print.execute",
		"manufacturing.bom.view", "manufacturing.work_order.view",
		"manufacturing.work_order.issue", "manufacturing.work_order.complete",
		"reporting.dashboard.view", "reporting.stock.view",
	}
}

func defaultRoles() []builtinRole {
	commonView := []string{
		"meta.document_type.view",
		"meta.enums.view",
		"masterdata.product.view",
		"masterdata.partner.view",
		"masterdata.warehouse.view",
		"masterdata.unit.view",
		"masterdata.category.view",
	}
	with := func(base []string, extra ...string) []string {
		out := make([]string, 0, len(base)+len(extra))
		out = append(out, base...)
		out = append(out, extra...)
		return out
	}
	docActions := func(resource string, actions ...string) []string {
		out := make([]string, 0, len(actions))
		for _, action := range actions {
			out = append(out, resource+"."+action)
		}
		return out
	}

	managerPermissions := make([]string, 0, len(meta.AllCodes()))
	for _, code := range meta.AllCodes() {
		switch code {
		case "system.user.manage", "system.role.manage":
			continue
		}
		managerPermissions = append(managerPermissions, code)
	}

	sales := with(commonView,
		docActions("sales.sales_order", "view", "create", "edit", "approve", "void")...)
	sales = append(sales, docActions("sales.sales_delivery", "view", "create", "edit", "approve", "void")...)
	sales = append(sales, docActions("sales.sales_return", "view", "create", "edit", "approve", "void")...)
	sales = append(sales, docActions("sales.retail_sale", "view", "create", "edit", "approve")...)
	sales = append(sales, docActions("sales.retail_return", "view", "create", "edit", "approve")...)
	sales = append(sales,
		"inventory.stock.view", "inventory.ledger.view",
		"printing.template.view", "printing.print.execute",
		"reporting.dashboard.view", "reporting.sales.view",
		"sales.partner_price.view",
	)

	purchasing := with(commonView,
		docActions("purchasing.purchase_receipt", "view", "create", "edit", "approve", "void")...)
	purchasing = append(purchasing, docActions("purchasing.purchase_return", "view", "create", "edit", "approve", "void")...)
	purchasing = append(purchasing,
		"inventory.stock.view", "inventory.ledger.view",
		"printing.template.view", "printing.print.execute",
		"reporting.dashboard.view", "reporting.purchase.view",
	)

	finance := []string{
		"meta.document_type.view", "meta.enums.view",
		"masterdata.product.view", "masterdata.partner.view", "masterdata.warehouse.view",
		"finance.payment.view", "finance.payment.create", "finance.payment.edit",
		"finance.payment.approve", "finance.payment.void",
		"finance.transfer.create", "finance.transfer.approve",
		"finance.account.view", "finance.account.create", "finance.account.edit",
		"finance.account.adjust",
		"finance.ar_ap.view", "finance.partner_statement.approve",
		"printing.template.view", "printing.print.execute",
		"reporting.dashboard.view", "reporting.sales.view", "reporting.purchase.view",
	}

	production := with(commonView,
		docActions("manufacturing.bom", "view", "create", "edit", "activate")...)
	production = append(production, docActions("manufacturing.work_order", "view", "create", "edit", "release", "issue", "report", "complete", "close")...)
	production = append(production,
		"manufacturing.laser.manage",
		"inventory.stock.view", "inventory.ledger.view",
		"printing.template.view", "printing.print.execute",
		"reporting.dashboard.view", "reporting.stock.view",
	)

	cashier := with(commonView,
		docActions("sales.retail_sale", "view", "create", "edit", "approve")...)
	cashier = append(cashier, docActions("sales.retail_return", "view", "create", "edit", "approve")...)
	cashier = append(cashier,
		"inventory.stock.view",
		"printing.template.view", "printing.print.execute",
		"reporting.dashboard.view",
	)

	return []builtinRole{
		{Code: WarehouseRoleCode, Name: "仓库角色", Description: "收发货、调拨、盘点与领料完工；价格与成本字段屏蔽", Permissions: warehousePermissions(), FieldMask: "full"},
		{Code: ManagerRoleCode, Name: "经营管理者", Description: "运营全权限；不含用户与角色管理", Permissions: managerPermissions, FieldMask: "none"},
		{Code: SalesRoleCode, Name: "销售", Description: "销售订单/出库/退货与零售；成本字段屏蔽", Permissions: sales, FieldMask: "costs"},
		{Code: PurchasingRoleCode, Name: "采购", Description: "采购入库/退货；成本与库存金额屏蔽", Permissions: purchasing, FieldMask: "costs"},
		{Code: FinanceRoleCode, Name: "财务", Description: "收付款、资金账户、应收应付与经营报表", Permissions: finance, FieldMask: "finance"},
		{Code: ProductionRoleCode, Name: "生产", Description: "BOM、工作单、领料/报工/完工；成本屏蔽", Permissions: production, FieldMask: "costs"},
		{Code: CashierRoleCode, Name: "零售店员", Description: "零售开单/退货；不可作废，成本屏蔽", Permissions: cashier, FieldMask: "costs"},
	}
}
