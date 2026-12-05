package printing

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strconv"
	"strings"
)

const maxDataImageBytes = 5 << 20 // 5 MiB

// RenderHTML turns a validated TemplateModel and an already-masked print
// context into a self-contained HTML document. It never emits user input as
// raw HTML: literal text is escaped before html/template parses it, and all
// variables go through html/template's contextual escaping.
func RenderHTML(model *TemplateModel, data map[string]any) (string, error) {
	if err := model.Validate(); err != nil {
		return "", err
	}
	if data == nil {
		data = map[string]any{}
	}
	ctx := renderContext{data: data, dotMatrix: model.IsDotMatrix()}
	var body strings.Builder
	for i := range model.Blocks {
		part, err := renderBlock(&model.Blocks[i], ctx, 0)
		if err != nil {
			return "", err
		}
		body.WriteString(part)
	}

	title := ""
	if doc, ok := data["document"].(map[string]any); ok {
		no, _ := doc["no"].(string)
		name, _ := doc["doc_type_name"].(string)
		title = strings.TrimSpace(name + " " + no)
	}
	if title == "" {
		title = "StockForge 单据"
	}

	var out strings.Builder
	out.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\"><head><meta charset=\"utf-8\">\n")
	out.WriteString("<title>")
	out.WriteString(html.EscapeString(title))
	out.WriteString("</title>\n<style>\n")
	out.WriteString(printCSS(model))
	out.WriteString("</style></head><body>\n")
	out.WriteString("<div class=\"sf-root\">\n")
	out.WriteString(body.String())
	out.WriteString("</div>\n</body></html>\n")
	return out.String(), nil
}

// RenderHTMLPages renders one template model against several data sets, one
// page per data set. It is used by product labels, where the same 40×30 mm (or
// user-defined) template is applied to every selected product.
func RenderHTMLPages(model *TemplateModel, pages []map[string]any) (string, error) {
	if err := model.Validate(); err != nil {
		return "", err
	}
	if len(pages) == 0 {
		return "", fmt.Errorf("at least one page is required")
	}
	var out strings.Builder
	out.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\"><head><meta charset=\"utf-8\">\n")
	out.WriteString("<title>StockForge 标签</title>\n<style>\n")
	out.WriteString(printCSS(model))
	out.WriteString("</style></head><body>\n")
	for i, data := range pages {
		if data == nil {
			data = map[string]any{}
		}
		ctx := renderContext{data: data, dotMatrix: model.IsDotMatrix()}
		var body strings.Builder
		for j := range model.Blocks {
			part, err := renderBlock(&model.Blocks[j], ctx, 0)
			if err != nil {
				return "", err
			}
			body.WriteString(part)
		}
		out.WriteString("<div class=\"sf-root\"")
		if i > 0 {
			out.WriteString(" style=\"break-before: page;\"")
		}
		out.WriteString(">\n")
		out.WriteString(body.String())
		out.WriteString("</div>\n")
	}
	out.WriteString("</body></html>\n")
	return out.String(), nil
}

// receiptPageHeightMM is the page height used for continuous receipt sizes.
// Chromium silently ignores `size: 58mm auto` and falls back to Letter, so the
// small-ticket sizes use a long fixed height instead. Content taller than this
// spills onto additional pages (the table header repeats).
const receiptPageHeightMM = 297

// pageCSSSize returns the value of the CSS @page size declaration. Fixed paper
// sizes become exact "<width> <height>" millimetres (swapped when LANDSCAPE is
// requested); receipt widths become "<width> <long-height>".
func pageCSSSize(size, orientation string) string {
	normalized := strings.ToUpper(strings.TrimSpace(size))
	if width, ok := continuousPageWidthsMM[normalized]; ok {
		height := float64(receiptPageHeightMM)
		if strings.EqualFold(strings.TrimSpace(orientation), "LANDSCAPE") {
			return mm(height) + " " + mm(width)
		}
		return mm(width) + " " + mm(height)
	}
	// Emit exact millimetres for fixed sizes. This keeps the generated PDF
	// (and therefore the printer form feed) aligned with the physical sheet,
	// including the 241/381 mm impact-printer paper.
	width, height := pageDimensionsMM(normalized, orientation)
	return mm(width) + " " + mm(height)
}

// pageNumberFormat finds the first page_number block and returns its format.
func pageNumberFormat(blocks []Block) string {
	for i := range blocks {
		switch blocks[i].Type {
		case BlockPageNumber:
			if blocks[i].Format != "" {
				return blocks[i].Format
			}
			return "第 {{page.current}} 页"
		case BlockHeader, BlockBody, BlockFooter:
			if format := pageNumberFormat(blocks[i].Blocks); format != "" {
				return format
			}
		case BlockRow:
			for j := range blocks[i].Columns {
				if format := pageNumberFormat(blocks[i].Columns[j].Blocks); format != "" {
					return format
				}
			}
		case BlockColumn:
			if format := pageNumberFormat(blocks[i].Blocks); format != "" {
				return format
			}
		}
	}
	return ""
}

var pageCounterRE = regexp.MustCompile(`\{\{\s*page\.(current|total)\s*\}\}`)

// pageNumberCSS converts a template page-number format into a CSS margin-box
// content expression using Chromium's page counters.
func pageNumberCSS(format string) string {
	var out strings.Builder
	last := 0
	for _, match := range pageCounterRE.FindAllStringSubmatchIndex(format, -1) {
		if match[0] > last {
			out.WriteString(cssString(format[last:match[0]]))
		}
		counter := "counter(page)"
		if format[match[2]:match[3]] == "total" {
			counter = "counter(pages)"
		}
		if out.Len() > 0 {
			out.WriteString(" ")
		}
		out.WriteString(counter)
		last = match[1]
	}
	if last < len(format) {
		if out.Len() > 0 {
			out.WriteString(" ")
		}
		out.WriteString(cssString(format[last:]))
	}
	if out.Len() == 0 {
		return cssString(format)
	}
	return out.String()
}

func cssString(value string) string {
	value = strings.ReplaceAll(value, `\`, `\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\r", "")
	return `"` + value + `"`
}

func printCSS(model *TemplateModel) string {
	dotMatrix := model.IsDotMatrix()
	fontSize := model.Theme.FontSize
	lineHeight := model.Theme.LineHeight
	textColor := model.Theme.Color
	pageNumberColor := "#555"
	pageNumberSize := 8.0
	if dotMatrix {
		// An impact printer has one ink colour and no halftones. Force large,
		// pure-black type so glyphs stay separated instead of smearing into a
		// solid block, and make the page-number box readable as well.
		if fontSize < dotMatrixMinFontPT {
			fontSize = dotMatrixMinFontPT
		}
		if lineHeight < dotMatrixMinLineHeight {
			lineHeight = dotMatrixMinLineHeight
		}
		textColor = "#000000"
		pageNumberColor = "#000000"
		pageNumberSize = 9
	}
	var b strings.Builder
	b.WriteString("@page { size: " + pageCSSSize(model.Page.Size, model.Page.Orientation) + "; margin: ")
	b.WriteString(mm(model.Page.Margin.Top) + " " + mm(model.Page.Margin.Right) + " " +
		mm(model.Page.Margin.Bottom) + " " + mm(model.Page.Margin.Left) + "; ")
	if format := pageNumberFormat(model.Blocks); format != "" {
		b.WriteString("@bottom-center { content: " + pageNumberCSS(format) + "; font-size: " + pt(pageNumberSize) + "; color: " + pageNumberColor + "; } ")
	}
	b.WriteString("}\n")
	b.WriteString("*, *::before, *::after { box-sizing: border-box; }\n")
	b.WriteString("html, body { margin: 0; padding: 0; }\n")
	b.WriteString("body { font-family: " + model.Theme.FontFamily + "; font-size: ")
	b.WriteString(pt(fontSize) + "; line-height: " + formatFloat(lineHeight) + "; color: " + textColor + "; }\n")
	scale, offsetX, offsetY := model.Page.PrintTransform()
	b.WriteString(".sf-root { width: 100%; ")
	if scale != 1 || offsetX != 0 || offsetY != 0 {
		b.WriteString("transform: translate(" + mm(offsetX) + ", " + mm(offsetY) + ") scale(" +
			formatFloat(scale) + "); transform-origin: top left; ")
	}
	b.WriteString("}\n")
	b.WriteString(".sf-body { width: 100%; }\n")
	b.WriteString(".sf-header { margin-bottom: 4mm; }\n")
	b.WriteString(".sf-footer { margin-top: 4mm; }\n")
	b.WriteString(".sf-row { display: flex; align-items: flex-start; }\n")
	b.WriteString(".sf-column { min-width: 0; }\n")
	b.WriteString(".sf-text { white-space: pre-wrap; word-break: break-word; }\n")
	b.WriteString(".sf-divider { width: 100%; }\n")
	b.WriteString(".sf-page-break { break-after: page; }\n")
	b.WriteString(".sf-table { width: 100%; border-collapse: collapse; table-layout: fixed; }\n")
	b.WriteString(".sf-table thead { display: table-header-group; }\n")
	b.WriteString(".sf-table thead.sf-norepeat { display: table-row-group; }\n")
	b.WriteString(".sf-table tr { break-inside: avoid; }\n")
	b.WriteString(".sf-table th, .sf-table td { border: 0.5pt solid #8a8f98; padding: 1.2mm 1.5mm; vertical-align: top; word-break: break-word; }\n")
	if dotMatrix {
		// No fills: the only ink an impact printer has is black.
		b.WriteString(".sf-table th { font-weight: 700; }\n")
	} else {
		b.WriteString(".sf-table th { background: #f2f4f7; font-weight: 600; }\n")
	}
	b.WriteString(".sf-sign { display: flex; justify-content: space-between; align-items: flex-start; break-inside: avoid; }\n")
	b.WriteString(".sf-sign-side { width: 48%; }\n")
	b.WriteString(".sf-sign-label { margin-bottom: 2mm; }\n")
	if !dotMatrix {
		b.WriteString(".sf-watermark { position: fixed; top: 50%; left: 50%; font-size: 48pt; font-weight: 700; color: #000; pointer-events: none; z-index: 0; white-space: nowrap; }\n")
	}
	b.WriteString(".sf-barcode, .sf-qrcode { display: inline-block; max-width: 100%; line-height: 0; }\n")
	b.WriteString(".sf-barcode-img, .sf-qrcode-img { display: block; }\n")
	b.WriteString(".sf-barcode-text { margin-top: 1mm; max-width: 100%; overflow: hidden; font-size: 8pt; line-height: 1.2; text-align: center; text-overflow: ellipsis; white-space: nowrap; }\n")
	if dotMatrix {
		// Overrides only: no filled cells (the ribbon would print a solid grey
		// block), pure black ink and heavier rules that survive a worn ribbon.
		b.WriteString("body, .sf-text, .sf-sign-label { color: #000000 !important; }\n")
		b.WriteString(".sf-table { border: 0.75pt solid #000000; }\n")
		b.WriteString(".sf-table th, .sf-table td { border: 0.75pt solid #000000 !important; padding: 1.6mm 1.5mm; color: #000000 !important; }\n")
		b.WriteString(".sf-table th { background: transparent !important; font-weight: 700; }\n")
		b.WriteString(".sf-divider { border-top-color: #000000 !important; }\n")
		b.WriteString(".sf-barcode-text { font-size: " + pt(dotMatrixMinFontPT) + "; line-height: 1.3; }\n")
	}
	return b.String()
}

// renderContext carries the print data plus output-mode flags down the block
// tree so text sizing and colour decisions are consistent at every depth.
type renderContext struct {
	data      map[string]any
	dotMatrix bool
}

func renderBlock(b *Block, ctx renderContext, depth int) (string, error) {
	if depth > maxBlockDepth {
		return "", fmt.Errorf("block nesting is too deep")
	}
	switch b.Type {
	case BlockHeader, BlockBody, BlockFooter:
		class := "sf-" + b.Type
		var inner strings.Builder
		for i := range b.Blocks {
			part, err := renderBlock(&b.Blocks[i], ctx, depth+1)
			if err != nil {
				return "", err
			}
			inner.WriteString(part)
		}
		if strings.TrimSpace(inner.String()) == "" {
			// Page numbers live in an @page margin box; an empty footer must not
			// occupy flow space or it can create a blank trailing page.
			return "", nil
		}
		return "<div class=\"" + class + "\">" + inner.String() + "</div>\n", nil
	case BlockText:
		content, err := renderText(b.Content, ctx.data)
		if err != nil {
			return "", err
		}
		style := ""
		if b.Style != nil {
			var parts []string
			fontSize := b.Style.FontSize
			if ctx.dotMatrix && fontSize > 0 && fontSize < dotMatrixMinFontPT {
				fontSize = dotMatrixMinFontPT
			}
			if fontSize > 0 {
				parts = append(parts, "font-size:"+pt(fontSize))
			}
			if b.Style.Bold {
				parts = append(parts, "font-weight:700")
			}
			if b.Style.Italic {
				parts = append(parts, "font-style:italic")
			}
			if b.Style.Align != "" {
				parts = append(parts, "text-align:"+b.Style.Align)
			}
			// An impact printer cannot reproduce subtle colours; the CSS also
			// forces black, but skipping the declaration keeps the output clean.
			if b.Style.Color != "" && !ctx.dotMatrix {
				parts = append(parts, "color:"+b.Style.Color)
			}
			if len(parts) > 0 {
				style = " style=\"" + strings.Join(parts, ";") + "\""
			}
		}
		return "<div class=\"sf-text\"" + style + ">" + content + "</div>\n", nil
	case BlockImage:
		src, err := resolveImageSource(ctx.data, b.Source)
		if err != nil {
			return "", err
		}
		if src == "" {
			return "", nil
		}
		if len(src) > maxDataImageBytes {
			return "", fmt.Errorf("image data URI is larger than %d bytes", maxDataImageBytes)
		}
		var style []string
		if b.Width > 0 {
			style = append(style, "width:"+formatFloat(b.Width)+"px")
		}
		if b.Height > 0 {
			style = append(style, "height:"+formatFloat(b.Height)+"px")
		}
		if b.Fit != "" {
			style = append(style, "object-fit:"+b.Fit)
		}
		attr := ""
		if len(style) > 0 {
			attr = " style=\"" + strings.Join(style, ";") + "\""
		}
		return "<img src=\"" + html.EscapeString(src) + "\" alt=\"\"" + attr + ">\n", nil
	case BlockRow:
		justify := ""
		switch b.Align {
		case "center":
			justify = "justify-content:center;"
		case "right":
			justify = "justify-content:flex-end;"
		case "justify":
			justify = "justify-content:space-between;"
		}
		var inner strings.Builder
		for i := range b.Columns {
			part, err := renderColumn(&b.Columns[i], ctx, depth+1)
			if err != nil {
				return "", err
			}
			inner.WriteString(part)
		}
		style := justify
		if b.Gap > 0 {
			style += "gap:" + mm(b.Gap) + ";"
		}
		styleAttr := ""
		if style != "" {
			styleAttr = " style=\"" + style + "\""
		}
		return "<div class=\"sf-row\"" + styleAttr + ">" + inner.String() + "</div>\n", nil
	case BlockColumn:
		return renderColumn(&Column{Width: b.WidthCSS, Blocks: b.Blocks}, ctx, depth+1)
	case BlockSpacer:
		height := b.Height
		if height <= 0 {
			height = 2
		}
		return "<div style=\"height:" + mm(height) + "\"></div>\n", nil
	case BlockDivider:
		color := b.Color
		if color == "" {
			color = modelColorDefault
		}
		thickness := b.Thickness
		if thickness <= 0 {
			thickness = 0.5
		}
		if ctx.dotMatrix {
			color = "#000000"
			if thickness < 0.75 {
				thickness = 0.75
			}
		}
		return "<div class=\"sf-divider\" style=\"border-top:" + formatFloat(thickness) + "pt solid " + color + "\"></div>\n", nil
	case BlockTable:
		return renderTable(b, ctx)
	case BlockSignature:
		return renderSignature(b, ctx)
	case BlockPageNumber:
		// Rendered by the @page bottom-center margin box so Chromium can use
		// real page counters and the footer never adds flow height.
		return "", nil
	case BlockWatermark:
		// A translucent watermark is a grey halftone; an impact printer either
		// drops it or smears a solid block over the text underneath.
		if ctx.dotMatrix {
			return "", nil
		}
		text, err := renderText(b.Text, ctx.data)
		if err != nil {
			return "", err
		}
		opacity := b.Opacity
		if opacity <= 0 {
			opacity = 0.08
		}
		angle := b.Angle
		if angle == 0 {
			angle = -30
		}
		return "<div class=\"sf-watermark\" style=\"opacity:" + formatFloat(opacity) + "; transform: translate(-50%, -50%) rotate(" + formatFloat(angle) + "deg);\">" + text + "</div>\n", nil
	case BlockPageBreak:
		return "<div class=\"sf-page-break\"></div>\n", nil
	case BlockBarcode:
		return renderBarcodeBlock(b, ctx.data)
	case BlockQRCode:
		return renderQRCodeBlock(b, ctx.data)
	default:
		return "", fmt.Errorf("unsupported block type %q", b.Type)
	}
}

const modelColorDefault = "#1f2328"

func renderColumn(col *Column, ctx renderContext, depth int) (string, error) {
	var inner strings.Builder
	for i := range col.Blocks {
		part, err := renderBlock(&col.Blocks[i], ctx, depth+1)
		if err != nil {
			return "", err
		}
		inner.WriteString(part)
	}
	style := ""
	if col.Width != "" {
		style = " style=\"width:" + col.Width + ";flex:0 0 " + col.Width + ";\""
	} else {
		style = " style=\"flex:1 1 0;\""
	}
	return "<div class=\"sf-column\"" + style + ">" + inner.String() + "</div>", nil
}

func renderTable(b *Block, ctx renderContext) (string, error) {
	value, ok := resolvePath(ctx.data, b.Source)
	if !ok || value == nil {
		return "", fmt.Errorf("table source %q is missing from the print context", b.Source)
	}
	rows, ok := value.([]map[string]any)
	if !ok {
		return "", fmt.Errorf("table source %q is not a line collection", b.Source)
	}
	var out strings.Builder
	out.WriteString("<table class=\"sf-table\">\n")
	if len(b.Columns) > 0 {
		out.WriteString("<colgroup>")
		for _, col := range b.Columns {
			if col.Width != "" {
				out.WriteString("<col style=\"width:" + col.Width + "\">")
			} else {
				out.WriteString("<col>")
			}
		}
		out.WriteString("</colgroup>\n")
	}
	headClass := ""
	if !b.HeaderRepeat {
		headClass = " class=\"sf-norepeat\""
	}
	out.WriteString("<thead" + headClass + "><tr>")
	for _, col := range b.Columns {
		align := ""
		if col.Align != "" {
			align = " style=\"text-align:" + col.Align + "\""
		}
		out.WriteString("<th" + align + ">" + html.EscapeString(col.Title) + "</th>")
	}
	out.WriteString("</tr></thead>\n<tbody>\n")
	rowStyle := ""
	if b.RowHeight > 0 {
		rowStyle = " style=\"height:" + mm(b.RowHeight) + "\""
	}
	for _, row := range rows {
		out.WriteString("<tr" + rowStyle + ">")
		for _, col := range b.Columns {
			cell, ok := row[col.Field]
			if !ok {
				return "", fmt.Errorf("table field %q is missing from the print context", col.Field)
			}
			text, err := formatCell(cell, col.Format)
			if err != nil {
				return "", err
			}
			align := ""
			if col.Align != "" {
				align = " style=\"text-align:" + col.Align + "\""
			}
			out.WriteString("<td" + align + ">" + html.EscapeString(text) + "</td>")
		}
		out.WriteString("</tr>\n")
	}
	out.WriteString("</tbody></table>\n")
	return out.String(), nil
}

func renderSignature(b *Block, ctx renderContext) (string, error) {
	// Signature labels flow naturally. A large fixed height used to reserve a
	// stamp area but could push an otherwise fitting signature onto a blank
	// trailing page; seals and images are now positioned as overlay layers.
	renderSlot := func(slot *SignatureSlot) (string, error) {
		if slot == nil {
			return "", nil
		}
		src, err := resolveImageSource(ctx.data, slot.Image)
		if err != nil {
			return "", err
		}
		label, err := renderText(slot.Label, ctx.data)
		if err != nil {
			return "", err
		}
		var inner strings.Builder
		inner.WriteString("<div class=\"sf-sign-label\">" + label + "</div>")
		if src != "" {
			if len(src) > maxDataImageBytes {
				return "", fmt.Errorf("signature image is larger than %d bytes", maxDataImageBytes)
			}
			inner.WriteString("<img src=\"" + html.EscapeString(src) + "\" alt=\"\" style=\"max-width:60mm;max-height:30mm;object-fit:contain;\">")
		}
		return "<div class=\"sf-sign-side\">" + inner.String() + "</div>", nil
	}
	left, err := renderSlot(b.Left)
	if err != nil {
		return "", err
	}
	right, err := renderSlot(b.Right)
	if err != nil {
		return "", err
	}
	return "<div class=\"sf-sign\">" + left + right + "</div>\n", nil
}

// renderText escapes literal text, validates expression presence and executes
// the resulting fragment with html/template. Unknown/missing variables return
// a readable error rather than a half-rendered document.
func renderText(content string, data map[string]any) (string, error) {
	segments, err := splitText(content)
	if err != nil {
		return "", err
	}
	var fragment strings.Builder
	for _, seg := range segments {
		if seg.Expr == nil {
			fragment.WriteString(html.EscapeString(seg.Literal))
			continue
		}
		value, ok := resolvePath(data, seg.Expr.Path)
		if !ok || value == nil {
			if !hasFilter(seg.Expr, "default") && !hasFilter(seg.Expr, "mask") {
				return "", fmt.Errorf("template variable %q is missing from the print context", seg.Expr.Path)
			}
		}
		fragment.WriteString("{{.")
		fragment.WriteString(seg.Expr.Path)
		for _, f := range seg.Expr.Filters {
			fragment.WriteString(" | ")
			fragment.WriteString(f.Name)
			if f.Arg != "" {
				fragment.WriteString(" ")
				fragment.WriteString(strconv.Quote(f.Arg))
			}
		}
		fragment.WriteString("}}")
	}
	tmpl, err := template.New("text").Funcs(templateFuncs()).Parse(fragment.String())
	if err != nil {
		return "", fmt.Errorf("parse text template: %w", err)
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, data); err != nil {
		return "", fmt.Errorf("execute text template: %w", err)
	}
	return out.String(), nil
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"money":     func(v any) string { return FormatMoney(v, 2) },
		"money4":    func(v any) string { return FormatMoney(v, 4) },
		"amount_cn": AmountCN,
		"date":      FormatDate,
		"datetime":  FormatDateTime,
		"upper":     func(v any) string { return filterText(v, strings.ToUpper) },
		"lower":     func(v any) string { return filterText(v, strings.ToLower) },
		"trim":      func(v any) string { return filterText(v, strings.TrimSpace) },
		"default":   DefaultValue,
		"mask":      MaskValue,
		"number":    FormatQuantity,
		"truncate":  truncateRunes,
		"cut":       cutRunes,
		"pad":       padNumber,
		"replace":   replaceText,
		"firstline": firstLine,
	}
}

// filterText preserves the masked sentinel instead of transforming "******".
func filterText(v any, fn func(string) string) string {
	if isMasked(v) {
		return MaskedText
	}
	return fn(fmt.Sprint(v))
}

func parseFilterInt(arg any) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(arg)))
	if err != nil || n < 1 || n > 9999 {
		return 0, fmt.Errorf("filter argument must be an integer between 1 and 9999")
	}
	return n, nil
}

// truncateRunes keeps at most n characters and marks the cut with an ellipsis.
// It counts runes so a Chinese character counts as one, which is what label
// designers expect when limiting a product name.
func truncateRunes(arg any, v any) (string, error) {
	if isMasked(v) {
		return MaskedText, nil
	}
	n, err := parseFilterInt(arg)
	if err != nil {
		return "", err
	}
	runes := []rune(fmt.Sprint(v))
	if len(runes) <= n {
		return string(runes), nil
	}
	if n == 1 {
		return "…", nil
	}
	return string(runes[:n-1]) + "…", nil
}

// cutRunes keeps at most n characters without adding an ellipsis.
func cutRunes(arg any, v any) (string, error) {
	if isMasked(v) {
		return MaskedText, nil
	}
	n, err := parseFilterInt(arg)
	if err != nil {
		return "", err
	}
	runes := []rune(fmt.Sprint(v))
	if len(runes) <= n {
		return string(runes), nil
	}
	return string(runes[:n]), nil
}

// padNumber left-pads a code with zeroes to the requested width, keeping a
// leading minus sign in front of the padding.
func padNumber(arg any, v any) (string, error) {
	if isMasked(v) {
		return MaskedText, nil
	}
	n, err := parseFilterInt(arg)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(fmt.Sprint(v))
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign = "-"
		text = strings.TrimPrefix(text, "-")
	}
	if width := n - len([]rune(text)); width > 0 {
		text = strings.Repeat("0", width) + text
	}
	return sign + text, nil
}

// replaceText replaces every occurrence of old with new using old=>new syntax.
func replaceText(arg any, v any) (string, error) {
	if isMasked(v) {
		return MaskedText, nil
	}
	rule := strings.TrimSpace(fmt.Sprint(arg))
	old, replacement, ok := strings.Cut(rule, "=>")
	if !ok {
		return "", fmt.Errorf("replace argument must look like old=>new")
	}
	return strings.ReplaceAll(fmt.Sprint(v), old, replacement), nil
}

// firstLine returns the first non-empty line, useful for multi-line addresses
// on a small label.
func firstLine(v any) string {
	if isMasked(v) {
		return MaskedText
	}
	for _, line := range strings.Split(fmt.Sprint(v), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func formatCell(value any, format string) (string, error) {
	if isMasked(value) {
		return MaskedText, nil
	}
	if value == nil {
		return "", nil
	}
	switch format {
	case "":
		return fmt.Sprint(value), nil
	case "money":
		return FormatMoney(value, 2), nil
	case "money4":
		return FormatMoney(value, 4), nil
	case "amount_cn":
		return AmountCN(value), nil
	case "date":
		return FormatDate(value), nil
	case "datetime":
		return FormatDateTime(value), nil
	case "upper":
		return strings.ToUpper(fmt.Sprint(value)), nil
	case "default":
		return fmt.Sprint(value), nil
	case "mask":
		return MaskedText, nil
	case "number":
		return FormatQuantity(value), nil
	case "truncate8":
		out, err := truncateRunes(8, value)
		return out, err
	case "truncate12":
		out, err := truncateRunes(12, value)
		return out, err
	case "truncate20":
		out, err := truncateRunes(20, value)
		return out, err
	default:
		return "", fmt.Errorf("unsupported cell format %q", format)
	}
}

func mm(v float64) string { return formatFloat(v) + "mm" }
func pt(v float64) string { return formatFloat(v) + "pt" }

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
