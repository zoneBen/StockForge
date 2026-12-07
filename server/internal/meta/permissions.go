package meta

// CatalogVersion increments whenever permission codes change; it is exposed
// to clients so they can detect a stale capability cache.
const CatalogVersion = 15

// Permission is one row of the permission catalog seeded into sys_permission.
type Permission struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Type       string `json:"type"` // MENU / ACTION / DATA / FIELD
	ParentCode string `json:"parent_code,omitempty"`
	Route      string `json:"route,omitempty"`
	SortNo     int    `json:"sort_no"`
}

// Catalog returns the full permission catalog in stable order.
func Catalog() []Permission {
	return []Permission{
		// Platform metadata.
		{"meta.document_type.view", "查看单据元数据", "MENU", "", "", 10},
		{"meta.enums.view", "查看枚举字典", "MENU", "", "", 11},
		{"meta.print_variables.view", "查看打印变量", "MENU", "", "", 12},

		// System.
		{"system.user.view", "查看用户", "MENU", "", "", 19},
		{"system.user.manage", "用户管理", "ACTION", "system.user.view", "", 20},
		{"system.role.view", "查看角色", "MENU", "", "", 21},
		{"system.role.manage", "角色管理", "ACTION", "system.role.view", "", 22},
		{"system.audit.view", "查看审计日志", "MENU", "", "", 23},
		{"system.company.view", "查看公司信息", "MENU", "", "", 24},
		{"system.company.manage", "编辑公司信息", "ACTION", "system.company.view", "", 25},
		{"system.backup.view", "查看数据备份", "MENU", "system.user.view", "", 26},
		{"system.backup.manage", "管理数据备份", "ACTION", "system.backup.view", "", 27},
		{"system.notification.view", "查看通知中心", "MENU", "", "", 28},
		{"system.notification.manage", "管理通知规则与渠道", "ACTION", "system.notification.view", "", 29},
		{"system.license.view", "查看授权管理", "MENU", "", "", 30},
		{"system.license.manage", "导入授权与授信客户端", "ACTION", "system.license.view", "", 31},

		// Master data.
		{"masterdata.product.view", "查看商品", "MENU", "", "", 100},
		{"masterdata.product.create", "新增商品", "ACTION", "masterdata.product.view", "", 101},
		{"masterdata.product.edit", "编辑商品", "ACTION", "masterdata.product.view", "", 102},
		{"masterdata.product.delete", "删除商品", "ACTION", "masterdata.product.view", "", 103},
		{"masterdata.partner.view", "查看客户供应商", "MENU", "", "", 110},
		{"masterdata.partner.create", "新增客户供应商", "ACTION", "masterdata.partner.view", "", 111},
		{"masterdata.partner.edit", "编辑客户供应商", "ACTION", "masterdata.partner.view", "", 112},
		{"masterdata.warehouse.view", "查看仓库", "MENU", "", "", 120},
		{"masterdata.warehouse.create", "新增仓库", "ACTION", "masterdata.warehouse.view", "", 121},
		{"masterdata.warehouse.edit", "编辑仓库", "ACTION", "masterdata.warehouse.view", "", 122},
		{"masterdata.unit.view", "查看单位", "MENU", "", "", 130},
		{"masterdata.category.view", "查看分类", "MENU", "", "", 131},

		// Purchasing.
		{"purchasing.purchase_order.view", "查看采购订单", "MENU", "", "", 200},
		{"purchasing.purchase_order.create", "新增采购订单", "ACTION", "purchasing.purchase_order.view", "", 201},
		{"purchasing.purchase_order.edit", "编辑采购订单", "ACTION", "purchasing.purchase_order.view", "", 202},
		{"purchasing.purchase_order.approve", "审核采购订单", "ACTION", "purchasing.purchase_order.view", "", 203},
		{"purchasing.purchase_order.void", "作废采购订单", "ACTION", "purchasing.purchase_order.view", "", 204},
		{"purchasing.purchase_receipt.view", "查看采购入库", "MENU", "", "", 210},
		{"purchasing.purchase_receipt.create", "新增采购入库", "ACTION", "purchasing.purchase_receipt.view", "", 211},
		{"purchasing.purchase_receipt.edit", "编辑采购入库", "ACTION", "purchasing.purchase_receipt.view", "", 212},
		{"purchasing.purchase_receipt.approve", "审核采购入库", "ACTION", "purchasing.purchase_receipt.view", "", 213},
		{"purchasing.purchase_receipt.void", "作废采购入库", "ACTION", "purchasing.purchase_receipt.view", "", 214},
		{"purchasing.purchase_return.view", "查看采购退货", "MENU", "", "", 220},
		{"purchasing.purchase_return.create", "新增采购退货", "ACTION", "purchasing.purchase_return.view", "", 221},
		{"purchasing.purchase_return.edit", "编辑采购退货", "ACTION", "purchasing.purchase_return.view", "", 222},
		{"purchasing.purchase_return.approve", "审核采购退货", "ACTION", "purchasing.purchase_return.view", "", 223},
		{"purchasing.purchase_return.void", "作废采购退货", "ACTION", "purchasing.purchase_return.view", "", 224},

		// Sales.
		{"sales.sales_order.view", "查看销售订单", "MENU", "", "", 300},
		{"sales.sales_order.create", "新增销售订单", "ACTION", "sales.sales_order.view", "", 301},
		{"sales.sales_order.edit", "编辑销售订单", "ACTION", "sales.sales_order.view", "", 302},
		{"sales.sales_order.approve", "审核销售订单", "ACTION", "sales.sales_order.view", "", 303},
		{"sales.sales_order.void", "作废销售订单", "ACTION", "sales.sales_order.view", "", 304},
		{"sales.sales_delivery.view", "查看销售出库", "MENU", "", "", 310},
		{"sales.sales_delivery.create", "新增销售出库", "ACTION", "sales.sales_delivery.view", "", 311},
		{"sales.sales_delivery.edit", "编辑销售出库", "ACTION", "sales.sales_delivery.view", "", 312},
		{"sales.sales_delivery.approve", "审核销售出库", "ACTION", "sales.sales_delivery.view", "", 313},
		{"sales.sales_delivery.void", "作废销售出库", "ACTION", "sales.sales_delivery.view", "", 314},
		{"sales.sales_return.view", "查看销售退货", "MENU", "", "", 320},
		{"sales.sales_return.create", "新增销售退货", "ACTION", "sales.sales_return.view", "", 321},
		{"sales.sales_return.edit", "编辑销售退货", "ACTION", "sales.sales_return.view", "", 322},
		{"sales.sales_return.approve", "审核销售退货", "ACTION", "sales.sales_return.view", "", 323},
		{"sales.sales_return.void", "作废销售退货", "ACTION", "sales.sales_return.view", "", 324},
		{"sales.retail_sale.view", "查看零售出库", "MENU", "", "", 330},
		{"sales.retail_sale.create", "新增零售出库", "ACTION", "sales.retail_sale.view", "", 331},
		{"sales.retail_sale.edit", "编辑零售出库", "ACTION", "sales.retail_sale.view", "", 332},
		{"sales.retail_sale.approve", "审核零售出库", "ACTION", "sales.retail_sale.view", "", 333},
		{"sales.retail_sale.void", "作废零售出库", "ACTION", "sales.retail_sale.view", "", 334},
		{"sales.retail_return.view", "查看零售退货", "MENU", "", "", 335},
		{"sales.retail_return.create", "新增零售退货", "ACTION", "sales.retail_return.view", "", 336},
		{"sales.retail_return.edit", "编辑零售退货", "ACTION", "sales.retail_return.view", "", 337},
		{"sales.retail_return.approve", "审核零售退货", "ACTION", "sales.retail_return.view", "", 338},
		{"sales.retail_return.void", "作废零售退货", "ACTION", "sales.retail_return.view", "", 339},
		{"sales.partner_price.view", "查看客户专属价", "MENU", "", "", 340},
		{"sales.partner_price.manage", "维护客户专属价", "ACTION", "sales.partner_price.view", "", 341},
		{"sales.credit.override", "超信用额度审批", "ACTION", "sales.sales_delivery.approve", "", 342},

		// Inventory.
		{"inventory.stock.view", "查看库存", "MENU", "", "", 400},
		{"inventory.stock.view_cost", "查看库存成本", "FIELD", "inventory.stock.view", "", 401},
		{"inventory.stock.export", "导出库存", "ACTION", "inventory.stock.view", "", 402},
		{"inventory.ledger.view", "查看库存流水", "MENU", "", "", 403},
		{"inventory.transfer.create", "库存调拨", "ACTION", "inventory.stock.view", "", 404},
		{"inventory.transfer.view", "查看调拨单", "MENU", "inventory.stock.view", "", 430},
		{"inventory.transfer.edit", "编辑调拨单", "ACTION", "inventory.transfer.view", "", 431},
		{"inventory.transfer.approve", "审核调拨单", "ACTION", "inventory.transfer.view", "", 432},
		{"inventory.transfer.void", "作废调拨单", "ACTION", "inventory.transfer.view", "", 433},
		{"inventory.stocktake.create", "库存盘点", "ACTION", "inventory.stock.view", "", 405},
		{"inventory.stocktake.view", "查看盘点单", "MENU", "inventory.stock.view", "", 440},
		{"inventory.stocktake.edit", "编辑盘点单", "ACTION", "inventory.stocktake.view", "", 441},
		{"inventory.stocktake.approve", "审核盘点单", "ACTION", "inventory.stocktake.view", "", 442},
		{"inventory.stocktake.void", "作废盘点单", "ACTION", "inventory.stocktake.view", "", 443},
		{"inventory.other_in.view", "查看其他入库", "MENU", "", "", 410},
		{"inventory.other_in.create", "新增其他入库", "ACTION", "inventory.other_in.view", "", 411},
		{"inventory.other_in.edit", "编辑其他入库", "ACTION", "inventory.other_in.view", "", 412},
		{"inventory.other_in.approve", "审核其他入库", "ACTION", "inventory.other_in.view", "", 413},
		{"inventory.other_in.void", "作废其他入库", "ACTION", "inventory.other_in.view", "", 414},
		{"inventory.other_out.view", "查看其他出库", "MENU", "", "", 420},
		{"inventory.other_out.create", "新增其他出库", "ACTION", "inventory.other_out.view", "", 421},
		{"inventory.other_out.edit", "编辑其他出库", "ACTION", "inventory.other_out.view", "", 422},
		{"inventory.other_out.approve", "审核其他出库", "ACTION", "inventory.other_out.view", "", 423},
		{"inventory.other_out.void", "作废其他出库", "ACTION", "inventory.other_out.view", "", 424},

		// Manufacturing.
		{"manufacturing.bom.view", "查看 BOM", "MENU", "", "", 500},
		{"manufacturing.bom.create", "新增 BOM", "ACTION", "manufacturing.bom.view", "", 501},
		{"manufacturing.bom.edit", "编辑 BOM", "ACTION", "manufacturing.bom.view", "", 502},
		{"manufacturing.bom.activate", "启用/停用 BOM", "ACTION", "manufacturing.bom.view", "", 503},
		{"manufacturing.bom.view_cost", "查看 BOM 成本", "FIELD", "manufacturing.bom.view", "", 504},
		{"manufacturing.work_order.view", "查看工作单", "MENU", "", "", 510},
		{"manufacturing.work_order.create", "新增工作单", "ACTION", "manufacturing.work_order.view", "", 511},
		{"manufacturing.work_order.edit", "编辑工作单", "ACTION", "manufacturing.work_order.view", "", 512},
		{"manufacturing.work_order.release", "下达工作单", "ACTION", "manufacturing.work_order.view", "", 513},
		{"manufacturing.work_order.issue", "领料/退料", "ACTION", "manufacturing.work_order.view", "", 514},
		{"manufacturing.work_order.report", "工作单报工", "ACTION", "manufacturing.work_order.view", "", 515},
		{"manufacturing.work_order.complete", "工作单完工", "ACTION", "manufacturing.work_order.view", "", 516},
		{"manufacturing.work_order.close", "关闭工作单", "ACTION", "manufacturing.work_order.view", "", 517},
		{"manufacturing.laser.manage", "管理激光文件与参数", "ACTION", "manufacturing.work_order.view", "", 518},

		// Finance.
		{"finance.payment.view", "查看收付款", "MENU", "", "", 600},
		{"finance.payment.create", "新增收付款", "ACTION", "finance.payment.view", "", 601},
		{"finance.payment.edit", "编辑收付款", "ACTION", "finance.payment.view", "", 602},
		{"finance.payment.approve", "审核收付款", "ACTION", "finance.payment.view", "", 603},
		{"finance.payment.void", "作废收付款", "ACTION", "finance.payment.view", "", 604},
		{"finance.transfer.create", "新增资金转账", "ACTION", "finance.payment.view", "", 605},
		{"finance.transfer.approve", "审核资金转账", "ACTION", "finance.payment.view", "", 606},
		{"finance.account.view", "查看资金账户", "MENU", "", "", 610},
		{"finance.account.create", "新增资金账户", "ACTION", "finance.account.view", "", 611},
		{"finance.account.edit", "编辑资金账户", "ACTION", "finance.account.view", "", 612},
		{"finance.account.adjust", "修正资金账户余额", "ACTION", "finance.account.view", "", 613},
		{"finance.ar_ap.view", "查看应收应付", "MENU", "", "", 620},
		{"finance.partner_statement.approve", "审核往来对账单", "ACTION", "finance.ar_ap.view", "", 621},

		// Contracts and printing.
		{"contract.contract.view", "查看合同", "MENU", "", "", 700},
		{"contract.contract.create", "新增合同", "ACTION", "contract.contract.view", "", 701},
		{"contract.contract.render", "生成合同 PDF", "ACTION", "contract.contract.view", "", 702},
		{"printing.template.view", "查看打印模板", "MENU", "", "", 710},
		{"printing.template.edit", "编辑打印模板", "ACTION", "printing.template.view", "", 711},
		{"printing.print.execute", "执行打印", "ACTION", "printing.template.view", "", 712},
		{"printing.job.manage", "管理后台打印任务", "ACTION", "printing.print.execute", "", 713},

		// Reporting.
		{"reporting.dashboard.view", "查看经营看板", "MENU", "", "", 790},
		{"approval.high_value.approve", "大额单据审批", "ACTION", "", "", 780},
		{"reporting.stock.view", "查看库存报表", "MENU", "", "", 800},
		{"reporting.sales.view", "查看销售报表", "MENU", "", "", 801},
		{"reporting.purchase.view", "查看采购报表", "MENU", "", "", 802},
	}
}

// AllCodes returns every permission code in catalog order.
func AllCodes() []string {
	catalog := Catalog()
	codes := make([]string, 0, len(catalog))
	for _, p := range catalog {
		codes = append(codes, p.Code)
	}
	return codes
}
