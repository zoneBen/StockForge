package purchasing

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/scope"
)

// PaymentMethodTotalDTO is one payment-method bucket of the retail daily close.
type PaymentMethodTotalDTO struct {
	PaymentMethod string `json:"payment_method"`
	SaleCount     int64  `json:"sale_count"`
	SalesAmount   string `json:"sales_amount"`
	ReturnCount   int64  `json:"return_count"`
	ReturnAmount  string `json:"return_amount"`
	NetAmount     string `json:"net_amount"`
}

// RetailDailyCloseTotalsDTO is the overall total of the retail daily close.
type RetailDailyCloseTotalsDTO struct {
	SaleCount    int64  `json:"sale_count"`
	SalesAmount  string `json:"sales_amount"`
	ReturnCount  int64  `json:"return_count"`
	ReturnAmount string `json:"return_amount"`
	NetAmount    string `json:"net_amount"`
	CashExpected string `json:"cash_expected"`
}

// RetailDailyCloseDTO is the counter close-of-day payload.
type RetailDailyCloseDTO struct {
	Date        string                    `json:"date"`
	WarehouseID *string                   `json:"warehouse_id,omitempty"`
	Methods     []PaymentMethodTotalDTO   `json:"methods"`
	Totals      RetailDailyCloseTotalsDTO `json:"totals"`
}

// isRetailDocType reports whether docType is a retail counter document.
func isRetailDocType(docType string) bool {
	switch normalizeDocType(docType) {
	case DocTypeRetailSale, DocTypeRetailReturn:
		return true
	default:
		return false
	}
}

// normalizePaymentMethod upper-cases and validates a payment method. An empty
// value is allowed (the caller then defaults or inherits one).
func normalizePaymentMethod(raw string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "":
		return "", true
	case PaymentCash:
		return PaymentCash, true
	case PaymentWechat:
		return PaymentWechat, true
	case PaymentAlipay:
		return PaymentAlipay, true
	case PaymentBank:
		return PaymentBank, true
	default:
		return "", false
	}
}

// resolvePaymentMethod validates the header value for a document type. Retail
// sales default to CASH; retail returns inherit the source sale's method when
// the caller omits it. Non-retail documents must not send one.
func resolvePaymentMethod(docType, raw string, source *Document) (string, error) {
	if !isRetailDocType(docType) {
		if strings.TrimSpace(raw) != "" {
			return "", apperr.Validation("payment_method is only supported for retail documents")
		}
		return "", nil
	}
	method, ok := normalizePaymentMethod(raw)
	if !ok {
		return "", apperr.Validation("payment_method must be CASH, WECHAT, ALIPAY or BANK")
	}
	if method == "" && docType == DocTypeRetailReturn && source != nil {
		if inherited, valid := normalizePaymentMethod(source.PaymentMethod); valid {
			method = inherited
		}
	}
	if method == "" {
		method = PaymentCash
	}
	return method, nil
}

// retailPaidAmount returns the paid_amount to persist for a retail transition.
// A sale is immediately paid (total), a return refunds cash (negative total),
// and unapprove/void reset it. Non-retail documents return nil so the finance
// module's paid_amount is never touched by this service.
func retailPaidAmount(docType, action string, total decimal.Decimal) *decimal.Decimal {
	if !isRetailDocType(docType) {
		return nil
	}
	zero := decimal.Zero
	if action != ActionApprove {
		return &zero
	}
	switch docType {
	case DocTypeRetailSale:
		amount := total
		return &amount
	case DocTypeRetailReturn:
		amount := total.Neg()
		return &amount
	default:
		return &zero
	}
}

// RetailDailyClose aggregates APPROVED retail documents for one business date
// within the caller's data scope. Cash expected is the CASH net (cash sales
// minus cash refunds) for the drawer reconciliation.
func (s *Service) RetailDailyClose(ctx context.Context, tenantID int64, caps *authx.Capabilities, businessDate time.Time, warehouseID int64) (*RetailDailyCloseDTO, error) {
	if businessDate.IsZero() {
		return nil, apperr.Validation("date is required")
	}
	day := dateOnly(businessDate)
	warehouseIDs, restricted := scope.WarehouseIDs(caps,
		PolicyResourceFor(DocTypeRetailSale), PolicyResourceFor(DocTypeRetailReturn))
	if warehouseID != 0 {
		if !scope.Contains(warehouseIDs, restricted, warehouseID) {
			return nil, apperr.NotFound("warehouse not found")
		}
		warehouseIDs = []string{idString(warehouseID)}
		restricted = true
	}
	buckets, err := s.store.AggregateRetailDaily(ctx, tenantID, day, warehouseIDs, restricted)
	if err != nil {
		return nil, internal(err)
	}

	type accumulator struct {
		saleCount   int64
		sales       decimal.Decimal
		returnCount int64
		returns     decimal.Decimal
	}
	byMethod := make(map[string]*accumulator, 4)
	for _, bucket := range buckets {
		method := strings.ToUpper(strings.TrimSpace(bucket.PaymentMethod))
		if method == "" {
			method = PaymentCash
		}
		acc, ok := byMethod[method]
		if !ok {
			acc = &accumulator{sales: decimal.Zero, returns: decimal.Zero}
			byMethod[method] = acc
		}
		switch bucket.DocType {
		case DocTypeRetailSale:
			acc.saleCount += bucket.Count
			acc.sales = acc.sales.Add(bucket.TotalAmount)
		case DocTypeRetailReturn:
			acc.returnCount += bucket.Count
			acc.returns = acc.returns.Add(bucket.TotalAmount)
		}
	}

	out := &RetailDailyCloseDTO{
		Date:    day.Format("2006-01-02"),
		Methods: make([]PaymentMethodTotalDTO, 0, len(byMethod)),
	}
	if warehouseID != 0 {
		id := idString(warehouseID)
		out.WarehouseID = &id
	}

	seen := make(map[string]bool, len(byMethod))
	appendMethod := func(method string, acc *accumulator) {
		seen[method] = true
		out.Methods = append(out.Methods, PaymentMethodTotalDTO{
			PaymentMethod: method,
			SaleCount:     acc.saleCount,
			SalesAmount:   dec.FormatAmount(acc.sales),
			ReturnCount:   acc.returnCount,
			ReturnAmount:  dec.FormatAmount(acc.returns),
			NetAmount:     dec.FormatAmount(acc.sales.Sub(acc.returns)),
		})
	}
	for _, method := range []string{PaymentCash, PaymentWechat, PaymentAlipay, PaymentBank} {
		if acc, ok := byMethod[method]; ok {
			appendMethod(method, acc)
		}
	}
	unknown := make([]string, 0)
	for method := range byMethod {
		if !seen[method] {
			unknown = append(unknown, method)
		}
	}
	sort.Strings(unknown)
	for _, method := range unknown {
		appendMethod(method, byMethod[method])
	}

	var (
		totalSales   = decimal.Zero
		totalReturns = decimal.Zero
		cashNet      = decimal.Zero
	)
	for _, method := range out.Methods {
		acc := byMethod[method.PaymentMethod]
		totalSales = totalSales.Add(acc.sales)
		totalReturns = totalReturns.Add(acc.returns)
		if method.PaymentMethod == PaymentCash {
			cashNet = acc.sales.Sub(acc.returns)
		}
	}
	out.Totals = RetailDailyCloseTotalsDTO{
		SaleCount:    sumSaleCount(out.Methods),
		SalesAmount:  dec.FormatAmount(totalSales),
		ReturnCount:  sumReturnCount(out.Methods),
		ReturnAmount: dec.FormatAmount(totalReturns),
		NetAmount:    dec.FormatAmount(totalSales.Sub(totalReturns)),
		CashExpected: dec.FormatAmount(cashNet),
	}
	return out, nil
}

func sumSaleCount(methods []PaymentMethodTotalDTO) int64 {
	var total int64
	for _, method := range methods {
		total += method.SaleCount
	}
	return total
}

func sumReturnCount(methods []PaymentMethodTotalDTO) int64 {
	var total int64
	for _, method := range methods {
		total += method.ReturnCount
	}
	return total
}
