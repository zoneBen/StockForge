package printing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/identity"
	"stockforge/server/internal/modules/purchasing"
)

// Built-in template codes. Seeding is idempotent: an existing code is never
// overwritten, so user edits survive server restarts.
const (
	BuiltinSalesOrderCode           = "BUILTIN_SALES_ORDER"
	BuiltinSalesOrderDotCode        = "BUILTIN_SALES_ORDER_241_DOT"
	BuiltinSalesOrderDotThirdCode   = "BUILTIN_SALES_ORDER_241_DOT3"
	BuiltinSalesContractCode        = "BUILTIN_SALES_CONTRACT"
	BuiltinSalesDeliveryCode        = "BUILTIN_SALES_DELIVERY"
	BuiltinPurchaseReceiptCode      = "BUILTIN_PURCHASE_RECEIPT"
	BuiltinProductionIssueCode      = "BUILTIN_PRODUCTION_ISSUE"
	BuiltinProductionReturnCode     = "BUILTIN_PRODUCTION_RETURN"
	BuiltinProductionReceiptCode    = "BUILTIN_PRODUCTION_RECEIPT"
	BuiltinRetailSaleCode           = "BUILTIN_RETAIL_SALE"
	BuiltinRetailReturnCode         = "BUILTIN_RETAIL_RETURN"
	BuiltinSalesReturnCode          = "BUILTIN_SALES_RETURN"
	BuiltinPurchaseReturnCode       = "BUILTIN_PURCHASE_RETURN"
	BuiltinTransferCode             = "BUILTIN_TRANSFER"
	BuiltinStocktakeEntryCode       = "BUILTIN_STOCKTAKE_ENTRY"
	BuiltinStocktakeAdjustCode      = "BUILTIN_STOCKTAKE_ADJUST"
	BuiltinOtherInCode              = "BUILTIN_OTHER_IN"
	BuiltinOtherOutCode             = "BUILTIN_OTHER_OUT"
	BuiltinPartnerStatementCode     = "BUILTIN_PARTNER_STATEMENT"
	BuiltinReceiptCode              = "BUILTIN_RECEIPT"
	BuiltinPaymentCode              = "BUILTIN_PAYMENT"
	BuiltinLabelSalesOrderCode      = "BUILTIN_LABEL_SALES_ORDER"
	BuiltinLabelSalesDeliveryCode   = "BUILTIN_LABEL_SALES_DELIVERY"
	BuiltinLabelPurchaseReceiptCode = "BUILTIN_LABEL_PURCHASE_RECEIPT"
	BuiltinLabelProductCode         = "BUILTIN_LABEL_PRODUCT"
)

// Seed installs the built-in templates, their version 1 snapshots and a
// default binding for each document type.
func Seed(ctx context.Context, db *sql.DB, ids *idgen.Generator, logger *slog.Logger) error {
	if db == nil || ids == nil {
		return fmt.Errorf("printing seed: database or id generator is nil")
	}
	store := NewStore(db, ids, clock.System{})
	termsIDs, err := seedBuiltinTerms(ctx, store)
	if err != nil {
		return err
	}
	created := 0
	for _, builtin := range builtinTemplates() {
		existing, err := store.GetTemplateByCode(ctx, identity.TenantID, builtin.code)
		if err == nil {
			termsID := termsIDs[builtin.termsCode]
			if existing.CurrentVersion == 1 {
				// Seeded built-ins stay at version 1 until a user saves them;
				// refresh their layout so existing installs receive new blocks
				// (such as the clause section) without creating a duplicate.
				if err := store.RefreshBuiltinTemplate(ctx, identity.TenantID, existing.ID, builtin.model, termsID); err != nil {
					return fmt.Errorf("printing seed: refresh %s: %w", builtin.code, err)
				}
			} else if termsID != 0 && existing.TermsID == nil {
				if err := store.SetTemplateTerms(ctx, identity.TenantID, existing.ID, termsID); err != nil {
					return fmt.Errorf("printing seed: bind terms %s: %w", builtin.code, err)
				}
			}
			if existing.IsDefault {
				if _, berr := store.ResolveDefaultBinding(ctx, identity.TenantID, builtin.docType); errors.Is(berr, ErrNotFound) {
					binding := &Binding{
						TenantID:   identity.TenantID,
						TemplateID: existing.ID,
						DocType:    builtin.docType,
						Priority:   100,
						IsDefault:  true,
					}
					if err := store.InsertBinding(ctx, audit.Actor{TenantID: identity.TenantID}, binding); err != nil {
						return fmt.Errorf("printing seed: repair binding %s: %w", builtin.code, err)
					}
				}
			}
			continue
		}
		if !errors.Is(err, ErrNotFound) {
			return fmt.Errorf("printing seed: load %s: %w", builtin.code, err)
		}

		isDefault := true
		if _, derr := store.DefaultTemplate(ctx, identity.TenantID, builtin.docType); derr == nil {
			isDefault = false
		} else if !errors.Is(derr, ErrNotFound) {
			return fmt.Errorf("printing seed: default template %s: %w", builtin.docType, derr)
		}
		model := builtin.model
		if err := model.Validate(); err != nil {
			return fmt.Errorf("printing seed: builtin %s invalid: %w", builtin.code, err)
		}
		t := &Template{
			ID:             ids.Next(),
			TenantID:       identity.TenantID,
			Code:           builtin.code,
			Name:           builtin.name,
			DocType:        builtin.docType,
			Engine:         EngineHTML,
			Model:          model,
			PageSize:       model.Page.Size,
			Orientation:    model.Page.Orientation,
			Status:         StatusActive,
			CurrentVersion: 1,
			IsDefault:      isDefault,
			CreatedBy:      0,
		}
		if termsID := termsIDs[builtin.termsCode]; termsID != 0 {
			id := termsID
			t.TermsID = &id
		}
		if err := store.InsertTemplate(ctx, audit.Actor{TenantID: identity.TenantID}, t); err != nil {
			return fmt.Errorf("printing seed: insert %s: %w", builtin.code, err)
		}
		created++
	}
	if logger != nil {
		logger.Info("seeded printing templates",
			slog.Int("created", created),
			slog.Int("builtins", len(builtinTemplates())))
	}
	return nil
}

type builtinTemplate struct {
	code      string
	name      string
	docType   string
	termsCode string
	model     TemplateModel
}

func builtinTemplates() []builtinTemplate {
	return []builtinTemplate{
		{BuiltinSalesOrderCode, "销售订单（内置）", purchasing.DocTypeSalesOrder, TermsSalesCode, businessModel("销售订单")},
		{BuiltinSalesOrderDotCode, "销售订单（针式 241 二等分）", purchasing.DocTypeSalesOrder, "", salesOrderDotMatrixModel("销售订单", "241X140")},
		{BuiltinSalesOrderDotThirdCode, "销售订单（针式 241 三等分）", purchasing.DocTypeSalesOrder, "", salesOrderDotMatrixModel("销售订单", "241X93")},
		{BuiltinSalesContractCode, "销售合同（内置）", purchasing.DocTypeSalesOrder, TermsSalesCode, contractModel("销售合同")},
		{BuiltinSalesDeliveryCode, "送货单（内置）", purchasing.DocTypeSalesDelivery, TermsSalesCode, businessModel("送货单")},
		{BuiltinSalesReturnCode, "销售退货单（内置）", purchasing.DocTypeSalesReturn, TermsReturnCode, businessModel("销售退货单")},
		{BuiltinPurchaseReceiptCode, "采购入库单（内置）", purchasing.DocTypePurchaseReceipt, TermsPurchaseCode, businessModel("采购入库单")},
		{BuiltinPurchaseReturnCode, "采购退货单（内置）", purchasing.DocTypePurchaseReturn, TermsReturnCode, businessModel("采购退货单")},
		{BuiltinTransferCode, "调拨单（内置）", purchasing.DocTypeTransfer, TermsInventoryCode, businessModel("调拨单")},
		{BuiltinStocktakeEntryCode, "盘点录入（内置）", purchasing.DocTypeStocktakeEntry, TermsInventoryCode, stocktakeModel("盘点录入")},
		{BuiltinStocktakeAdjustCode, "盘点复盘（内置）", purchasing.DocTypeStocktakeAdjust, TermsInventoryCode, stocktakeModel("盘点复盘")},
		{BuiltinOtherInCode, "其他入库单（内置）", purchasing.DocTypeOtherIn, TermsInventoryCode, businessModel("其他入库单")},
		{BuiltinOtherOutCode, "其他出库单（内置）", purchasing.DocTypeOtherOut, TermsInventoryCode, businessModel("其他出库单")},
		{BuiltinProductionIssueCode, "生产领料单（内置）", DocTypeProductionIssue, TermsProductionCode, businessModel("生产领料单")},
		{BuiltinProductionReturnCode, "生产退料单（内置）", DocTypeProductionReturn, TermsProductionCode, businessModel("生产退料单")},
		{BuiltinProductionReceiptCode, "完工入库单（内置）", DocTypeProductionReceipt, TermsProductionCode, businessModel("完工入库单")},
		{BuiltinRetailSaleCode, "零售小票（内置）", DocTypeRetailSale, "", retailReceiptModel("零售小票", "谢谢惠顾，欢迎再次光临！", false)},
		{BuiltinRetailReturnCode, "零售退货小票（内置）", DocTypeRetailReturn, "", retailReceiptModel("零售退货小票", "退货已完成，感谢惠顾！", true)},
		{BuiltinPartnerStatementCode, "往来对账单（内置）", DocTypePartnerStatement, TermsStatementCode, statementModel("往来对账单")},
		{BuiltinReceiptCode, "收款单（内置）", DocTypeReceipt, "", paymentModel("收款单")},
		{BuiltinPaymentCode, "付款单（内置）", DocTypePayment, "", paymentModel("付款单")},
		{BuiltinLabelSalesOrderCode, "销售订单标签（内置 40×30）", DocTypeLabelSalesOrder, "", labelModel("销售订单")},
		{BuiltinLabelSalesDeliveryCode, "销售出库标签（内置 40×30）", DocTypeLabelSalesDelivery, "", labelModel("出库单")},
		{BuiltinLabelPurchaseReceiptCode, "采购入库标签（内置 40×30）", DocTypeLabelPurchaseReceipt, "", labelModel("入库单")},
		{BuiltinLabelProductCode, "商品标签（内置 40×30）", DocTypeLabelProduct, "", labelModel("")},
	}
}

// labelModel is the built-in product label: a large product name, code/spec
// line, CODE128 barcode and an optional document footer. The page size is a
// starting point; every part (size, margins, blocks) is editable in the
// template designer.
func labelModel(footer string) TemplateModel {
	blocks := []Block{
		textBlock("{{product.name}}", &TextStyle{FontSize: 9, Bold: true}),
		textBlock("{{product.code}} · {{product.spec}}", &TextStyle{FontSize: 7}),
		{Type: BlockSpacer, Height: 1},
		{
			Type:        BlockBarcode,
			Content:     "{{product.barcode}}",
			BarcodeType: "CODE128",
			Width:       33,
			Height:      9,
			ShowText:    true,
		},
	}
	if footer != "" {
		blocks = append(blocks,
			Block{Type: BlockSpacer, Height: 1},
			textBlock(footer+" {{document.doc_no}}", &TextStyle{FontSize: 6, Align: "right"}),
		)
	}
	return TemplateModel{
		SchemaVersion: SchemaVersion,
		Page: PageSpec{
			Size:        "40X30",
			Orientation: "PORTRAIT",
			Margin:      Margin{Top: 2, Right: 2, Bottom: 2, Left: 2},
		},
		Theme: ThemeSpec{
			FontFamily:  `"Microsoft YaHei", "Noto Sans CJK SC", sans-serif`,
			FontSize:    7,
			LineHeight:  1.25,
			Color:       "#111111",
			AccentColor: "#111111",
		},
		Blocks: []Block{
			{Type: BlockBody, Blocks: blocks},
		},
	}
}

// businessModel is the shared A4 document layout: company header, partner
// block, line table, RMB uppercase total, signature and page number.
func businessModel(title string) TemplateModel {
	return TemplateModel{
		SchemaVersion: SchemaVersion,
		Page: PageSpec{
			Size:        "A4",
			Orientation: "PORTRAIT",
			Margin:      Margin{Top: 18, Right: 18, Bottom: 18, Left: 15},
		},
		Theme: ThemeSpec{
			FontFamily:  `"Noto Sans CJK SC", "Microsoft YaHei", "Source Han Sans SC", sans-serif`,
			FontSize:    10.5,
			LineHeight:  1.5,
			Color:       "#1f2328",
			AccentColor: "#1a5fb4",
		},
		Blocks: []Block{
			{
				Type: BlockHeader,
				Blocks: []Block{
					{
						Type: BlockRow,
						Columns: []Column{
							{Width: "16%", Blocks: []Block{{
								Type: BlockImage, Source: "company.logo", Width: 56, Height: 56, Fit: "contain",
							}}},
							{Width: "84%", Blocks: []Block{
								textBlock("{{company.name}}", &TextStyle{FontSize: 16, Bold: true}),
								textBlock("地址：{{company.address | default(\"-\")}}　电话：{{company.phone | default(\"-\")}}", nil),
								textBlock("税号：{{company.tax_no | default(\"-\")}}　开户行：{{company.bank_name | default(\"-\")}} {{company.bank_account | default(\"-\")}}", nil),
							}},
						},
					},
					{Type: BlockDivider, Thickness: 1, Color: "#1f2328"},
				},
			},
			{
				Type: BlockBody,
				Blocks: []Block{
					textBlock(title, &TextStyle{FontSize: 20, Bold: true, Align: "center"}),
					{Type: BlockSpacer, Height: 2},
					{
						Type:  BlockRow,
						Align: "justify",
						Columns: []Column{
							{Width: "55%", Blocks: []Block{textBlock("单据编号：{{document.no}}", nil)}},
							{Width: "45%", Blocks: []Block{textBlock("单据日期：{{document.doc_date | date}}", &TextStyle{Align: "right"})}},
						},
					},
					textBlock("往来单位：{{partner.name}}　　联系人：{{partner.contact | default(\"-\")}}　　电话：{{partner.phone | default(\"-\")}}", nil),
					textBlock("地址：{{partner.address | default(\"-\")}}　　仓库：{{document.warehouse_name | default(\"-\")}}", nil),
					textBlock("源单号：{{document.source_doc_no | default(\"-\")}}　　状态：{{document.status_name}}", nil),
					{Type: BlockSpacer, Height: 4},
					{
						Type:         BlockTable,
						Source:       "document.lines",
						HeaderRepeat: true,
						Columns: []Column{
							{Field: "line_no", Title: "序号", Width: "6%", Align: "center"},
							{Field: "product_name", Title: "商品名称", Width: "24%"},
							{Field: "spec", Title: "规格型号", Width: "18%"},
							{Field: "quantity", Title: "数量", Width: "10%", Align: "right"},
							{Field: "unit_name", Title: "单位", Width: "8%", Align: "center"},
							{Field: "unit_price", Title: "单价", Width: "16%", Align: "right", Format: "money"},
							{Field: "amount", Title: "金额", Width: "18%", Align: "right", Format: "money"},
						},
					},
					{Type: BlockSpacer, Height: 4},
					{
						Type:  BlockRow,
						Align: "justify",
						Columns: []Column{
							{Width: "66%", Blocks: []Block{textBlock("合计金额（大写）：{{document.total_amount | amount_cn}}", nil)}},
							{Width: "34%", Blocks: []Block{textBlock("￥{{document.total_amount | money}}", &TextStyle{Bold: true, Align: "right"})}},
						},
					},
					{Type: BlockSpacer, Height: 4},
					textBlock("备注：{{document.remark | default(\"-\")}}", nil),
					{Type: BlockSpacer, Height: 6},
					textBlock("约定条款", &TextStyle{Bold: true}),
					textBlock("{{terms.content}}", nil),
					{Type: BlockSpacer, Height: 8},
					{
						Type:   BlockSignature,
						Height: 45,
						Left:   &SignatureSlot{Label: "客户签收：", Image: "partner.seal"},
						Right:  &SignatureSlot{Label: "制单：{{document.created_by_name | default(\"-\")}}"},
					},
				},
			},
			{
				Type: BlockFooter,
				Blocks: []Block{
					{Type: BlockPageNumber, Format: "第 {{page.current}} 页"},
				},
			},
		},
	}
}

// salesOrderDotMatrixModel is a compact 241 mm fan-fold sales order for impact
// printers. size selects the two-up ("241 二等分", 241×140 mm) or three-up
// ("241 三等分", 241×93 mm) form. It is tuned for a single continuous sheet: no
// logo, no grey fills and no long clause section, with the 12pt monochrome body
// that the DOT_MATRIX renderer enforces.
func salesOrderDotMatrixModel(title, size string) TemplateModel {
	// The third-cut (93 mm) form only has room for a minimal order: fold the
	// warehouse into the customer line and drop the address/remark rows that
	// the two-up form can afford.
	compact := size == "241X93"
	customerLine := "客户：{{partner.name}}　联系人：{{partner.contact | default(\"-\")}}　电话：{{partner.phone | default(\"-\")}}"
	if compact {
		customerLine = "客户：{{partner.name}}　电话：{{partner.phone | default(\"-\")}}　仓：{{document.warehouse_name | default(\"-\")}}"
	}
	bodyBlocks := []Block{textBlock(customerLine, nil)}
	if !compact {
		bodyBlocks = append(bodyBlocks, Block{
			Type:  BlockRow,
			Align: "justify",
			Columns: []Column{
				{Width: "72%", Blocks: []Block{
					textBlock("地址：{{partner.address | default(\"-\")}}", nil),
				}},
				{Width: "28%", Blocks: []Block{
					textBlock("仓库：{{document.warehouse_name | default(\"-\")}}", &TextStyle{Align: "right"}),
				}},
			},
		})
	}
	bodyBlocks = append(bodyBlocks, Block{
		Type:         BlockTable,
		Source:       "document.lines",
		HeaderRepeat: true,
		RowHeight:    6,
		Columns: []Column{
			{Field: "line_no", Title: "序号", Width: "6%", Align: "center"},
			{Field: "product_name", Title: "商品名称", Width: "26%"},
			{Field: "spec", Title: "规格型号", Width: "18%"},
			{Field: "quantity", Title: "数量", Width: "10%", Align: "right", Format: "number"},
			{Field: "unit_name", Title: "单位", Width: "8%", Align: "center"},
			{Field: "unit_price", Title: "单价", Width: "15%", Align: "right", Format: "money"},
			{Field: "amount", Title: "金额", Width: "17%", Align: "right", Format: "money"},
		},
	}, Block{
		Type:  BlockRow,
		Align: "justify",
		Columns: []Column{
			{Width: "68%", Blocks: []Block{
				textBlock("合计（大写）：{{document.total_amount | amount_cn}}", nil),
			}},
			{Width: "32%", Blocks: []Block{
				textBlock("￥{{document.total_amount | money}}", &TextStyle{Bold: true, Align: "right"}),
			}},
		},
	})
	if !compact {
		bodyBlocks = append(bodyBlocks, textBlock("备注：{{document.remark | default(\"-\")}}", nil))
	}
	bodyBlocks = append(bodyBlocks, Block{
		Type:  BlockSignature,
		Left:  &SignatureSlot{Label: "客户签收："},
		Right: &SignatureSlot{Label: "制单：{{document.created_by_name | default(\"-\")}}"},
	})

	return TemplateModel{
		SchemaVersion: SchemaVersion,
		Page: PageSpec{
			Size:        size,
			Orientation: "PORTRAIT",
			PrinterType: PrinterTypeDotMatrix,
			// A 241 mm roll exposes about 203 mm of printable width. The 25 mm
			// side margins leave a 191 mm content area, and the -15 mm print
			// offset keeps its right edge inside the printable strip. The
			// offset is a template parameter, editable in the visual editor.
			Margin:       Margin{Top: 5, Right: 25, Bottom: 5, Left: 25},
			PrintOffsetX: -15,
		},
		Theme: ThemeSpec{
			// SimHei has uniform strokes (no thin horizontals), which keeps
			// 24-pin impact output legible after rasterisation.
			FontFamily:  `"SimHei", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif`,
			FontSize:    12,
			LineHeight:  1.4,
			Color:       "#000000",
			AccentColor: "#000000",
		},
		Blocks: []Block{
			{
				Type: BlockHeader,
				Blocks: []Block{
					{
						Type:  BlockRow,
						Align: "justify",
						Columns: []Column{
							{Width: "62%", Blocks: []Block{
								textBlock("{{company.name}}", &TextStyle{FontSize: 13, Bold: true}),
							}},
							{Width: "38%", Blocks: []Block{
								textBlock(title, &TextStyle{FontSize: 16, Bold: true, Align: "right"}),
							}},
						},
					},
					{
						Type:  BlockRow,
						Align: "justify",
						Columns: []Column{
							{Width: "55%", Blocks: []Block{
								textBlock("单号：{{document.no}}", nil),
							}},
							{Width: "45%", Blocks: []Block{
								textBlock("日期：{{document.doc_date | date}}", &TextStyle{Align: "right"}),
							}},
						},
					},
					{Type: BlockDivider, Thickness: 0.75, Color: "#000000"},
				},
			},
			{
				Type:   BlockBody,
				Blocks: bodyBlocks,
			},
			{
				Type: BlockFooter,
				Blocks: []Block{
					{Type: BlockPageNumber, Format: "第 {{page.current}} 页"},
				},
			},
		},
	}
}

// statementModel is the A4 monthly partner-statement layout: company header,
// period metadata, a balance summary row, the statement line table, the RMB
// uppercase closing balance and a signature block.
func statementModel(title string) TemplateModel {
	return TemplateModel{
		SchemaVersion: SchemaVersion,
		Page: PageSpec{
			Size:        "A4",
			Orientation: "PORTRAIT",
			Margin:      Margin{Top: 18, Right: 18, Bottom: 18, Left: 15},
		},
		Theme: ThemeSpec{
			FontFamily:  `"Noto Sans CJK SC", "Microsoft YaHei", "Source Han Sans SC", sans-serif`,
			FontSize:    10.5,
			LineHeight:  1.5,
			Color:       "#1f2328",
			AccentColor: "#1a5fb4",
		},
		Blocks: []Block{
			{
				Type: BlockHeader,
				Blocks: []Block{
					{
						Type: BlockRow,
						Columns: []Column{
							{Width: "16%", Blocks: []Block{{
								Type: BlockImage, Source: "company.logo", Width: 56, Height: 56, Fit: "contain",
							}}},
							{Width: "84%", Blocks: []Block{
								textBlock("{{company.name}}", &TextStyle{FontSize: 16, Bold: true}),
								textBlock("地址：{{company.address | default(\"-\")}}　电话：{{company.phone | default(\"-\")}}", nil),
								textBlock("税号：{{company.tax_no | default(\"-\")}}", nil),
							}},
						},
					},
					{Type: BlockDivider, Thickness: 1, Color: "#1f2328"},
				},
			},
			{
				Type: BlockBody,
				Blocks: []Block{
					textBlock(title, &TextStyle{FontSize: 20, Bold: true, Align: "center"}),
					{Type: BlockSpacer, Height: 2},
					textBlock("往来单位：{{partner.name}}　编码：{{partner.code}}", nil),
					textBlock("对账期间：{{statement.period_start | date}} 至 {{statement.period_end | date}}　状态：{{statement.status_name}}", nil),
					{Type: BlockSpacer, Height: 3},
					{
						Type:  BlockRow,
						Align: "justify",
						Columns: []Column{
							{Width: "25%", Blocks: []Block{textBlock("期初余额\n￥{{statement.opening_balance | money}}", &TextStyle{Bold: true})}},
							{Width: "25%", Blocks: []Block{textBlock("本期增加\n￥{{statement.increase_total | money}}", &TextStyle{Bold: true})}},
							{Width: "25%", Blocks: []Block{textBlock("本期减少\n￥{{statement.decrease_total | money}}", &TextStyle{Bold: true})}},
							{Width: "25%", Blocks: []Block{textBlock("期末余额\n￥{{statement.closing_balance | money}}", &TextStyle{Bold: true, Align: "right"})}},
						},
					},
					{Type: BlockSpacer, Height: 3},
					{
						Type:         BlockTable,
						Source:       TableSourceStatementLines,
						HeaderRepeat: true,
						Columns: []Column{
							{Field: "date", Title: "日期", Width: "16%", Align: "center"},
							{Field: "doc_no", Title: "单号", Width: "18%"},
							{Field: "type_name", Title: "类型", Width: "12%"},
							{Field: "summary", Title: "摘要", Width: "22%"},
							{Field: "increase", Title: "增加", Width: "11%", Align: "right", Format: "money"},
							{Field: "decrease", Title: "减少", Width: "11%", Align: "right", Format: "money"},
							{Field: "balance", Title: "余额", Width: "10%", Align: "right", Format: "money"},
						},
					},
					{Type: BlockSpacer, Height: 3},
					textBlock("期末余额（大写）：{{statement.closing_balance | amount_cn}}", &TextStyle{Bold: true}),
					{Type: BlockSpacer, Height: 6},
					textBlock("约定条款", &TextStyle{Bold: true}),
					textBlock("{{terms.content}}", nil),
					{Type: BlockSpacer, Height: 8},
					{
						Type:   BlockSignature,
						Height: 45,
						Left:   &SignatureSlot{Label: "单位盖章："},
						Right:  &SignatureSlot{Label: "制单：{{user.display_name}}"},
					},
				},
			},
			{
				Type: BlockFooter,
				Blocks: []Block{
					{Type: BlockPageNumber, Format: "第 {{page.current}} 页"},
				},
			},
		},
	}
}

// contractModel is the external sales-contract layout. It uses the same line
// and clause sections and stamps the uploaded company seal on the last page.
func contractModel(title string) TemplateModel {
	m := businessModel(title)
	// A contract shows the salesperson next to the source/clause metadata and
	// signs off with the document creator.
	for i := range m.Blocks {
		if m.Blocks[i].Type != BlockBody {
			continue
		}
		blocks := m.Blocks[i].Blocks
		for j := range blocks {
			if blocks[j].Type != BlockText || !strings.HasPrefix(blocks[j].Content, "源单号：") {
				continue
			}
			salesperson := textBlock("销售员：{{document.salesperson_name | default(\"-\")}}", nil)
			blocks = append(blocks[:j+1], append([]Block{salesperson}, blocks[j+1:]...)...)
			break
		}
		m.Blocks[i].Blocks = blocks
	}
	m.Seal = &SealSpec{
		Enabled: true,
		Page:    "LAST",
		X:       145,
		Y:       228,
		Width:   42,
		Opacity: 0.9,
	}
	return m
}

// stocktakeModel reuses the business layout but shows both the book quantity
// and the physically counted quantity.
func stocktakeModel(title string) TemplateModel {
	m := businessModel(title)
	for i, block := range m.Blocks {
		if block.Type != BlockBody {
			continue
		}
		for j, inner := range block.Blocks {
			if inner.Type != BlockTable {
				continue
			}
			inner.Columns = []Column{
				{Field: "line_no", Title: "序号", Width: "6%", Align: "center"},
				{Field: "product_name", Title: "商品名称", Width: "26%"},
				{Field: "spec", Title: "规格型号", Width: "18%"},
				{Field: "quantity", Title: "账面数量", Width: "12%", Align: "right"},
				{Field: "counted_quantity", Title: "实盘数量", Width: "12%", Align: "right"},
				{Field: "unit_name", Title: "单位", Width: "8%", Align: "center"},
				{Field: "amount", Title: "金额", Width: "18%", Align: "right", Format: "money"},
			}
			block.Blocks[j] = inner
		}
		m.Blocks[i] = block
	}
	return m
}

// retailReceiptModel is the 58mm thermal-receipt layout: compact company
// header, document meta, four-column line table, total and a thank-you footer.
// It deliberately avoids signature blocks and page numbers (single short
// ticket). Payment method is omitted because it is not part of the registered
// print context yet.
func retailReceiptModel(title, footer string, isReturn bool) TemplateModel {
	bodyBlocks := []Block{
		textBlock(title, &TextStyle{FontSize: 9, Bold: true, Align: "center"}),
		{Type: BlockSpacer, Height: 1},
		textBlock("单号：{{document.no}}", nil),
		textBlock("日期：{{document.doc_date | date}}", nil),
		textBlock("客户：{{partner.name | default(\"散客\")}}", nil),
		textBlock("支付：{{document.payment_method_name | default(\"-\")}}", nil),
	}
	if isReturn {
		bodyBlocks = append(bodyBlocks, textBlock("原单号：{{document.source_doc_no | default(\"-\")}}", nil))
	}
	bodyBlocks = append(bodyBlocks,
		Block{Type: BlockDivider, Thickness: 0.5, Color: "#1f2328"},
		Block{
			Type:         BlockTable,
			Source:       "document.lines",
			HeaderRepeat: true,
			Columns: []Column{
				{Field: "product_name", Title: "商品", Width: "42%"},
				{Field: "quantity", Title: "数量", Width: "16%", Align: "right", Format: "number"},
				{Field: "unit_price", Title: "单价", Width: "20%", Align: "right", Format: "money"},
				{Field: "amount", Title: "金额", Width: "22%", Align: "right", Format: "money"},
			},
		},
		Block{Type: BlockDivider, Thickness: 0.5, Color: "#1f2328"},
		textBlock("数量合计：{{document.total_qty | number}}", &TextStyle{FontSize: 7.5}),
		textBlock("合计：￥{{document.total_amount | money}}", &TextStyle{FontSize: 9, Bold: true, Align: "right"}),
		Block{Type: BlockSpacer, Height: 2},
	)
	return TemplateModel{
		SchemaVersion: SchemaVersion,
		Page: PageSpec{
			Size:        "58MM",
			Orientation: "PORTRAIT",
			Margin:      Margin{Top: 3, Right: 3, Bottom: 3, Left: 3},
		},
		Theme: ThemeSpec{
			FontFamily:  `"Noto Sans CJK SC", "Microsoft YaHei", "Source Han Sans SC", sans-serif`,
			FontSize:    8,
			LineHeight:  1.3,
			Color:       "#1f2328",
			AccentColor: "#1a5fb4",
		},
		Blocks: []Block{
			{
				Type: BlockHeader,
				Blocks: []Block{
					textBlock("{{company.name}}", &TextStyle{FontSize: 10.5, Bold: true, Align: "center"}),
					textBlock("电话：{{company.phone | default(\"-\")}}", &TextStyle{FontSize: 7, Align: "center"}),
					{Type: BlockDivider, Thickness: 0.5, Color: "#1f2328"},
				},
			},
			{Type: BlockBody, Blocks: bodyBlocks},
			{
				Type: BlockFooter,
				Blocks: []Block{
					{Type: BlockDivider, Thickness: 0.5, Color: "#1f2328"},
					textBlock(footer, &TextStyle{FontSize: 7.5, Align: "center"}),
				},
			},
		},
	}
}

func textBlock(content string, style *TextStyle) Block {
	return Block{Type: BlockText, Content: content, Style: style}
}
