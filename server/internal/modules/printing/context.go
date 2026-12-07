package printing

import (
	"strconv"
	"strings"
	"time"

	"stockforge/server/internal/meta"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// CompanyProfile is the subset of sys_company_profile used by templates.
type CompanyProfile struct {
	Name        string
	ShortName   string
	Address     string
	Phone       string
	Email       string
	TaxNo       string
	BankName    string
	BankAccount string
	Website     string
	LogoFileID  int64
	SealFileID  int64
}

// PageInfo is the page counter exposed as page.current/page.total.
type PageInfo struct {
	Current int
	Total   int
}

// buildPrintData assembles the only context templates can see. Everything is
// copied out of DTOs; the caller applies field masking before rendering.
func buildPrintData(company CompanyProfile, terms *Terms, partner *masterdata.PartnerDTO, doc *purchasing.DocumentDTO, userDisplay string, page PageInfo, now time.Time) map[string]any {
	companyMap := map[string]any{
		"name":         company.Name,
		"short_name":   company.ShortName,
		"address":      company.Address,
		"phone":        company.Phone,
		"email":        company.Email,
		"tax_no":       company.TaxNo,
		"bank_name":    company.BankName,
		"bank_account": company.BankAccount,
		"website":      company.Website,
		// The bundled mark is the fallback; an uploaded company logo replaces
		// it through attachLogoImage after the profile is loaded. Seal stays
		// empty until the seal loader resolves it.
		"logo":   defaultLogo(),
		"seal":   "",
		"asset":  map[string]any{},
		"assets": []map[string]any{},
	}

	partnerMap := map[string]any{
		"name":         "",
		"code":         "",
		"partner_type": "",
		"contact":      "",
		"phone":        "",
		"address":      "",
		"tax_no":       "",
		"bank_name":    "",
		"bank_account": "",
		"seal":         "",
	}
	if partner != nil {
		partnerMap["name"] = partner.Name
		partnerMap["code"] = partner.Code
		partnerMap["partner_type"] = partner.PartnerType
		partnerMap["contact"] = deref(partner.Contact)
		partnerMap["phone"] = deref(partner.Phone)
		partnerMap["address"] = deref(partner.Address)
		partnerMap["tax_no"] = deref(partner.TaxNo)
		partnerMap["bank_name"] = deref(partner.BankName)
		partnerMap["bank_account"] = deref(partner.BankAccount)
	}
	if partnerMap["name"] == "" && doc != nil && doc.Partner != nil {
		partnerMap["name"] = doc.Partner.Name
	}

	docMap := map[string]any{
		"no":                  "",
		"doc_no":              "",
		"doc_type":            "",
		"doc_type_name":       "",
		"doc_date":            "",
		"status":              "",
		"status_name":         "",
		"total_qty":           "0",
		"total_amount":        "0",
		"discount_amount":     "0",
		"tax_amount":          "0",
		"debt_amount":         "0",
		"paid_amount":         "0",
		"payment_method":      "",
		"payment_method_name": "",
		"remark":              "",
		"source_doc_no":       "",
		"warehouse_name":      "",
		"partner_name":        "",
		"approved_at":         "",
		"created_by_name":     "",
		"approved_by_name":    "",
		"salesperson_name":    "",
		"handler_name":        "",
		"lines":               []map[string]any{},
	}
	if doc != nil {
		docMap["no"] = doc.DocNo
		docMap["doc_no"] = doc.DocNo
		docMap["doc_type"] = doc.DocType
		docMap["doc_type_name"] = docTypeName(doc.DocType)
		docMap["doc_date"] = doc.DocDate
		docMap["status"] = doc.Status
		docMap["status_name"] = statusName(doc.Status)
		docMap["total_qty"] = doc.TotalQty
		docMap["total_amount"] = doc.TotalAmount
		docMap["discount_amount"] = doc.DiscountAmount
		docMap["tax_amount"] = doc.TaxAmount
		docMap["debt_amount"] = doc.DebtAmount
		docMap["payment_method"] = doc.PaymentMethod
		docMap["payment_method_name"] = paymentMethodName(doc.PaymentMethod)
		docMap["remark"] = doc.Remark
		docMap["source_doc_no"] = doc.SourceDocNo
		if doc.Warehouse != nil {
			docMap["warehouse_name"] = doc.Warehouse.Name
		}
		if doc.Partner != nil {
			docMap["partner_name"] = doc.Partner.Name
		}
		if doc.ApprovedAt != nil {
			docMap["approved_at"] = *doc.ApprovedAt
		}
		docMap["created_by_name"] = doc.CreatedByName
		docMap["approved_by_name"] = doc.ApprovedByName
		if doc.Salesperson != nil {
			docMap["salesperson_name"] = doc.Salesperson.Name
		}
		if doc.Handler != nil {
			docMap["handler_name"] = doc.Handler.Name
		}
		lines := make([]map[string]any, 0, len(doc.Lines))
		for _, line := range doc.Lines {
			lines = append(lines, map[string]any{
				"line_no":            line.LineNo,
				"product_code":       line.ProductCode,
				"product_name":       line.ProductName,
				"spec":               deref(line.Spec),
				"unit_name":          line.UnitName,
				"quantity":           line.Quantity,
				"unit_price":         line.UnitPrice,
				"amount":             line.Amount,
				"batch_no":           line.BatchNo,
				"remark":             line.Remark,
				"fulfilled_quantity": line.FulfilledQuantity,
				"returned_quantity":  line.ReturnedQuantity,
				"counted_quantity":   deref(line.CountedQuantity),
			})
		}
		docMap["lines"] = lines
	}

	pageMap := map[string]any{
		"current": strconv.Itoa(page.Current),
		"total":   strconv.Itoa(page.Total),
	}

	termsMap := map[string]any{
		"name":    "",
		"code":    "",
		"content": "",
	}
	if terms != nil {
		partnerName, _ := partnerMap["name"].(string)
		docNo, _ := docMap["no"].(string)
		docDate, _ := docMap["doc_date"].(string)
		termsMap["name"] = terms.Name
		termsMap["code"] = terms.Code
		termsMap["content"] = expandTermsContent(
			terms.Content, docDate, docNo, partnerName, company.Name, now,
		)
	}

	return map[string]any{
		"company":  companyMap,
		"partner":  partnerMap,
		"document": docMap,
		"terms":    termsMap,
		"page":     pageMap,
		"user": map[string]any{
			"display_name": userDisplay,
		},
		"system": map[string]any{
			"today":        now.Format("2006-01-02"),
			"company_name": company.Name,
		},
	}
}

// SampleData returns a deterministic demo context for template previews that
// have no document id. It goes through the same masking path as real data.
func SampleData(company CompanyProfile, terms *Terms, userDisplay, docType string, now time.Time) map[string]any {
	if strings.TrimSpace(company.Name) == "" {
		company.Name = "示例公司"
		company.ShortName = "示例公司"
	}
	partner := &masterdata.PartnerDTO{
		Name:        "示例客户",
		Code:        "CUS-DEMO-001",
		PartnerType: masterdata.PartnerCustomer,
		Contact:     strPtr("王小明"),
		Phone:       strPtr("138-0000-0000"),
		Address:     strPtr("示例市示例区示例路 88 号"),
		TaxNo:       strPtr("91310000DEMO00001X"),
		BankName:    strPtr("示例银行示例支行"),
		BankAccount: strPtr("6222 0000 0000 0000"),
	}
	docNo := "SAMPLE-" + docType
	doc := &purchasing.DocumentDTO{
		DocumentSummaryDTO: purchasing.DocumentSummaryDTO{
			DocNo:          docNo,
			DocType:        docType,
			DocDate:        now.Format("2006-01-02"),
			Status:         purchasing.StatusApproved,
			TotalQty:       "12.000000",
			TotalAmount:    "156.0000",
			DiscountAmount: "0.0000",
			TaxAmount:      "0.0000",
			DebtAmount:     "156.0000",
			Remark:         "本预览使用样例数据，不对应真实业务单据。",
			CreatedByName:  "制单人",
			ApprovedByName: "审核人",
			Salesperson:    &purchasing.PersonRef{ID: "1", Name: "销售员"},
			Handler:        &purchasing.PersonRef{ID: "2", Name: "出库员"},
			Partner:        &purchasing.PartnerRef{Name: partner.Name},
			Warehouse:      &purchasing.WarehouseRef{Name: "主仓"},
		},
		Lines: []purchasing.LineDTO{
			{LineNo: 1, ProductCode: "FIN-BM-001", ProductName: "金属书签", Spec: strPtr("标准款 80×30mm"), UnitName: "片", Quantity: "10.000000", UnitPrice: "12.500000", Amount: "125.0000", FulfilledQuantity: "0.000000", ReturnedQuantity: "0.000000"},
			{LineNo: 2, ProductCode: "RAW-BOX-001", ProductName: "包装盒", Spec: strPtr("牛皮纸"), UnitName: "个", Quantity: "2.000000", UnitPrice: "15.500000", Amount: "31.0000", FulfilledQuantity: "0.000000", ReturnedQuantity: "0.000000"},
		},
	}
	data := buildPrintData(company, terms, partner, doc, userDisplay, PageInfo{Current: 1, Total: 1}, now)
	// Product variables always resolve during previews so label templates can
	// be designed before any product is selected.
	data["product"] = map[string]any{
		"id": "1", "code": "FIN-BM-001", "name": "金属书签", "spec": "标准款 80×30mm",
		"model": "BM-01", "brand": "示例品牌", "barcode": "6900000000001",
		"unit_name": "片", "category_name": "示例分类", "product_type": "FINISHED",
	}
	// Statement variables always resolve during previews; a non-statement
	// template simply ignores them.
	data["statement"] = sampleStatementData(now)
	return data
}

func docTypeName(docType string) string {
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case DocTypeProductionIssue:
		return "生产领料单"
	case DocTypeProductionReturn:
		return "生产退料单"
	case DocTypeProductionReceipt:
		return "完工入库单"
	case DocTypeRetailSale:
		return "零售小票"
	case DocTypeRetailReturn:
		return "零售退货小票"
	case DocTypePartnerStatement:
		return "往来对账单"
	case DocTypeReceipt:
		return "收款单"
	case DocTypePayment:
		return "付款单"
	case DocTypeLabelSalesOrder:
		return "销售订单标签"
	case DocTypeLabelSalesDelivery:
		return "销售出库标签"
	case DocTypeLabelPurchaseReceipt:
		return "采购入库标签"
	case DocTypeLabelProduct:
		return "商品标签"
	}
	if dt, ok := meta.Get(docType); ok {
		return dt.Name
	}
	return docType
}

func statusName(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case purchasing.StatusDraft:
		return "草稿"
	case purchasing.StatusSubmitted:
		return "已提交"
	case purchasing.StatusApproved:
		return "已审核"
	case purchasing.StatusVoid:
		return "已作废"
	default:
		return status
	}
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func strPtr(v string) *string { return &v }

func paymentMethodName(method string) string {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "CASH":
		return "现金"
	case "WECHAT":
		return "微信"
	case "ALIPAY":
		return "支付宝"
	case "BANK":
		return "银行卡"
	default:
		return method
	}
}
