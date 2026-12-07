package printing

import (
	"fmt"
	"strconv"
	"strings"
)

// variableDef describes one entry of the server-side variable registry. The
// registry is the only source of names a template may reference; it is also
// what the future designer variable panel will read.
type variableDef struct {
	Label     string
	Sensitive bool
}

// variableRegistry lists every allowed template variable (docs/05 §3).
var variableRegistry = map[string]variableDef{
	"company.name":         {Label: "公司名称"},
	"company.short_name":   {Label: "公司简称"},
	"company.address":      {Label: "公司地址"},
	"company.phone":        {Label: "公司电话"},
	"company.email":        {Label: "公司邮箱"},
	"company.tax_no":       {Label: "公司税号"},
	"company.bank_name":    {Label: "开户行"},
	"company.bank_account": {Label: "银行账号"},
	"company.website":      {Label: "公司网站"},
	"company.logo":         {Label: "公司 Logo"},
	"company.seal":         {Label: "公司印章"},

	"partner.name":         {Label: "往来单位名称"},
	"partner.code":         {Label: "往来单位编码"},
	"partner.partner_type": {Label: "往来单位类型"},
	"partner.contact":      {Label: "联系人"},
	"partner.phone":        {Label: "联系电话"},
	"partner.address":      {Label: "地址"},
	"partner.tax_no":       {Label: "税号"},
	"partner.bank_name":    {Label: "开户行"},
	"partner.bank_account": {Label: "银行账号"},
	"partner.seal":         {Label: "对方印章"},

	"document.no":                  {Label: "单据编号"},
	"document.doc_no":              {Label: "单据编号"},
	"document.doc_type":            {Label: "单据类型"},
	"document.doc_type_name":       {Label: "单据类型名称"},
	"document.doc_date":            {Label: "单据日期"},
	"document.status":              {Label: "单据状态"},
	"document.status_name":         {Label: "单据状态名称"},
	"document.total_qty":           {Label: "数量合计"},
	"document.total_amount":        {Label: "金额合计", Sensitive: true},
	"document.discount_amount":     {Label: "折扣金额", Sensitive: true},
	"document.tax_amount":          {Label: "税额", Sensitive: true},
	"document.debt_amount":         {Label: "未结金额", Sensitive: true},
	"document.payment_method":      {Label: "支付方式"},
	"document.payment_method_name": {Label: "支付方式名称"},
	"document.remark":              {Label: "备注"},
	"document.source_doc_no":       {Label: "源单号"},
	"document.warehouse_name":      {Label: "仓库"},
	"document.partner_name":        {Label: "往来单位"},
	"document.approved_at":         {Label: "审核时间"},
	"document.created_by_name":     {Label: "制单人"},
	"document.approved_by_name":    {Label: "审核人"},
	"document.salesperson_name":    {Label: "销售人员"},
	"document.handler_name":        {Label: "出库人员"},
	"document.serial_no":           {Label: "流水号"},
	"document.account_name":        {Label: "结算账户"},
	"document.payment_type_name":   {Label: "收付类型"},

	"product.id":            {Label: "商品ID"},
	"product.code":          {Label: "商品编码"},
	"product.name":          {Label: "商品名称"},
	"product.spec":          {Label: "规格型号"},
	"product.model":         {Label: "型号"},
	"product.brand":         {Label: "品牌"},
	"product.barcode":       {Label: "条码"},
	"product.unit_name":     {Label: "单位"},
	"product.category_name": {Label: "商品分类"},
	"product.product_type":  {Label: "商品类型"},

	"page.current": {Label: "当前页"},
	"page.total":   {Label: "总页数"},

	"user.display_name": {Label: "当前用户"},

	"system.today":        {Label: "系统日期"},
	"system.company_name": {Label: "公司名称"},

	"terms.code":    {Label: "条款代码"},
	"terms.name":    {Label: "条款名称"},
	"terms.content": {Label: "条款内容"},

	"statement.period":          {Label: "对账期间"},
	"statement.period_start":    {Label: "对账起始日期"},
	"statement.period_end":      {Label: "对账截止日期"},
	"statement.opening_balance": {Label: "期初余额", Sensitive: true},
	"statement.increase_total":  {Label: "本期增加合计", Sensitive: true},
	"statement.decrease_total":  {Label: "本期减少合计", Sensitive: true},
	"statement.closing_balance": {Label: "期末余额", Sensitive: true},
	"statement.line_count":      {Label: "对账明细数量"},
	"statement.status":          {Label: "对账状态"},
	"statement.status_name":     {Label: "对账状态名称"},
}

// lineFieldRegistry lists the table columns a template may bind to.
var lineFieldRegistry = map[string]string{
	"line_no":            "序号",
	"product_code":       "商品编码",
	"product_name":       "商品名称",
	"spec":               "规格型号",
	"unit_name":          "单位",
	"quantity":           "数量",
	"unit_price":         "单价",
	"amount":             "金额",
	"batch_no":           "批次",
	"remark":             "备注",
	"fulfilled_quantity": "已出库数量",
	"returned_quantity":  "已退货数量",
	"counted_quantity":   "实盘数量",
}

// TableSourceStatementLines is the statement line collection source.
const TableSourceStatementLines = "statement.lines"

// statementLinesFieldRegistry lists the columns a statement line table may
// bind to. It is separate from lineFieldRegistry because the row shapes differ.
var statementLinesFieldRegistry = map[string]string{
	"date":      "日期",
	"doc_no":    "单号",
	"type":      "类型",
	"type_name": "类型名称",
	"summary":   "摘要",
	"increase":  "增加",
	"decrease":  "减少",
	"balance":   "余额",
}

// allocationFieldRegistry lists the columns of a receipt/payment allocation
// table (the bills a settlement closes).
var allocationFieldRegistry = map[string]string{
	"line_no":       "序号",
	"bill_doc_no":   "单据编号",
	"bill_doc_type": "单据类型",
	"bill_date":     "业务日期",
	"bill_total":    "单据金额",
	"bill_paid":     "已核销",
	"amount":        "本次金额",
}

// creditFieldRegistry lists the columns of a return-credit table.
var creditFieldRegistry = map[string]string{
	"line_no":       "序号",
	"return_doc_no": "退货单号",
	"target_doc_no": "抵扣账单",
	"amount":        "抵扣金额",
}

// attachmentFieldRegistry lists the columns of a voucher attachment table.
var attachmentFieldRegistry = map[string]string{
	"file_name":    "文件名",
	"content_type": "类型",
}

// tableSources are the only collection variables a table may render.
var tableSources = map[string]string{
	"document.lines":          "商品明细",
	TableSourceStatementLines: "对账明细",
	"document.allocations":    "收付核销明细",
	"document.credits":        "退货抵扣明细",
	"document.attachments":    "凭据附件",
}

// tableFieldRegistries maps each table source to its allowed columns.
var tableFieldRegistries = map[string]map[string]string{
	"document.lines":          lineFieldRegistry,
	TableSourceStatementLines: statementLinesFieldRegistry,
	"document.allocations":    allocationFieldRegistry,
	"document.credits":        creditFieldRegistry,
	"document.attachments":    attachmentFieldRegistry,
}

// allowedFilters is the whitelist registered into html/template. Nothing that
// can read files, environment variables or execute commands is exposed.
var allowedFilters = map[string]struct{}{
	"money": {}, "money4": {}, "amount_cn": {}, "date": {},
	"datetime": {}, "upper": {}, "lower": {}, "default": {}, "mask": {},
	"number": {}, "truncate": {}, "cut": {}, "trim": {}, "pad": {},
	"replace": {}, "firstline": {},
}

// filterArgRule describes how a filter's single argument is validated.
type filterArgRule struct {
	accepts  bool
	required bool
}

var filterArgRules = map[string]filterArgRule{
	"default":  {accepts: true, required: true},
	"truncate": {accepts: true, required: true},
	"cut":      {accepts: true, required: true},
	"pad":      {accepts: true, required: true},
	"replace":  {accepts: true, required: true},
}

func validateFilterArg(name, arg string) error {
	rule := filterArgRules[name]
	arg = strings.TrimSpace(arg)
	if rule.required && arg == "" {
		return fmt.Errorf("filter %s requires an argument", name)
	}
	if !rule.accepts && arg != "" {
		return fmt.Errorf("filter %s does not accept an argument", name)
	}
	switch name {
	case "truncate", "cut", "pad":
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 || n > 9999 {
			return fmt.Errorf("filter %s argument must be an integer between 1 and 9999", name)
		}
	case "replace":
		if !strings.Contains(arg, "=>") {
			return fmt.Errorf("filter replace argument must look like old=>new")
		}
	}
	return nil
}

type textFilter struct {
	Name string
	Arg  string
}

type textExpression struct {
	Raw     string
	Path    string
	Filters []textFilter
}

type textSegment struct {
	Literal string
	Expr    *textExpression
}

// splitText divides content into escaped literal segments and {{...}}
// expressions. Unbalanced delimiters are a template error.
func splitText(content string) ([]textSegment, error) {
	var out []textSegment
	rest := content
	for {
		start := strings.Index(rest, "{{")
		if start < 0 {
			if strings.Contains(rest, "}}") {
				return nil, fmt.Errorf("unexpected }} in text content")
			}
			if rest != "" {
				out = append(out, textSegment{Literal: rest})
			}
			return out, nil
		}
		if start > 0 {
			out = append(out, textSegment{Literal: rest[:start]})
		}
		rest = rest[start+2:]
		end := strings.Index(rest, "}}")
		if end < 0 {
			return nil, fmt.Errorf("unclosed {{ in text content")
		}
		raw := rest[:end]
		expr, err := parseExpression(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, textSegment{Expr: expr})
		rest = rest[end+2:]
	}
}

func parseTextExpressions(content string) ([]*textExpression, error) {
	segments, err := splitText(content)
	if err != nil {
		return nil, err
	}
	out := make([]*textExpression, 0, len(segments))
	for _, seg := range segments {
		if seg.Expr != nil {
			out = append(out, seg.Expr)
		}
	}
	return out, nil
}

func parseExpression(raw string) (*textExpression, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty {{}} expression")
	}
	parts := strings.Split(raw, "|")
	path := strings.TrimSpace(parts[0])
	path = strings.TrimPrefix(path, ".")
	if path == "" || !variableRE.MatchString(path) {
		return nil, fmt.Errorf("invalid template variable expression %q", raw)
	}
	expr := &textExpression{Raw: raw, Path: path}
	for _, part := range parts[1:] {
		f, err := parseFilter(part)
		if err != nil {
			return nil, err
		}
		expr.Filters = append(expr.Filters, f)
	}
	if len(expr.Filters) > 20 {
		return nil, fmt.Errorf("too many filters in %q", raw)
	}
	return expr, nil
}

func parseFilter(raw string) (textFilter, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return textFilter{}, fmt.Errorf("empty filter in template expression")
	}
	name := raw
	rest := ""
	if idx := strings.IndexAny(raw, " \t("); idx >= 0 {
		name = strings.TrimSpace(raw[:idx])
		rest = strings.TrimSpace(raw[idx:])
	}
	if !filterNameRE.MatchString(name) {
		return textFilter{}, fmt.Errorf("invalid filter name %q", name)
	}
	if strings.HasPrefix(rest, "(") && strings.HasSuffix(rest, ")") {
		rest = strings.TrimSpace(rest[1 : len(rest)-1])
	}
	rest = strings.TrimSpace(rest)
	rest = strings.Trim(rest, `"'`)
	return textFilter{Name: name, Arg: rest}, nil
}

func hasFilter(expr *textExpression, name string) bool {
	for _, f := range expr.Filters {
		if f.Name == name {
			return true
		}
	}
	return false
}

// resolvePath walks a dotted path through nested map[string]any values.
func resolvePath(data map[string]any, path string) (any, bool) {
	var current any = data
	for _, part := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		value, ok := m[part]
		if !ok {
			return nil, false
		}
		current = value
	}
	return current, true
}

// resolveImageSource returns an empty string for a missing image variable, a
// validated data URI, or an error for anything else.
func resolveImageSource(data map[string]any, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if isDataImage(raw) {
		return raw, nil
	}
	path := strings.TrimPrefix(raw, ".")
	isAsset := companyAssetRE.MatchString(path)
	if !isAsset && !variableRE.MatchString(path) {
		return "", fmt.Errorf("image source %q is not a variable or data URI", raw)
	}
	if !isAsset {
		if _, ok := variableRegistry[path]; !ok {
			return "", fmt.Errorf("unknown image variable %q", path)
		}
	}
	value, ok := resolvePath(data, path)
	if !ok || value == nil {
		return "", nil
	}
	s, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("image variable %q is not a string", path)
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if !isDataImage(s) {
		return "", fmt.Errorf("image variable %q must contain a data URI", path)
	}
	return s, nil
}

func isDataImage(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	for _, prefix := range []string{
		"data:image/png;base64,",
		"data:image/jpeg;base64,",
		"data:image/jpg;base64,",
		"data:image/gif;base64,",
		"data:image/webp;base64,",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
