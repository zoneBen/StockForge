// Package printing implements the TemplateModel -> HTML -> PDF pipeline,
// template bindings and the print log (docs/05 §1-§6, §8; docs/08 §8).
//
// The JSON TemplateModel is the single source of truth. Rendering never
// executes user-provided HTML, scripts or commands: text blocks are escaped
// before html/template sees them and only a small filter whitelist is exposed.
package printing

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// SchemaVersion is the only TemplateModel schema accepted by this server.
const SchemaVersion = 1

// EngineHTML is the only rendering engine for M2-C.
const EngineHTML = "HTML"

// Template statuses.
const (
	StatusDraft    = "DRAFT"
	StatusActive   = "ACTIVE"
	StatusInactive = "INACTIVE"
)

// Block types supported by the HTML renderer.
const (
	BlockHeader     = "header"
	BlockBody       = "body"
	BlockFooter     = "footer"
	BlockText       = "text"
	BlockImage      = "image"
	BlockRow        = "row"
	BlockColumn     = "column"
	BlockSpacer     = "spacer"
	BlockDivider    = "divider"
	BlockTable      = "table"
	BlockSignature  = "signature"
	BlockPageNumber = "page_number"
	BlockWatermark  = "watermark"
	BlockPageBreak  = "page_break"
	BlockBarcode    = "barcode"
	BlockQRCode     = "qrcode"
)

// Barcode symbologies accepted by the barcode block.
const (
	BarcodeCode128 = "CODE128"
	BarcodeCode39  = "CODE39"
	BarcodeEAN13   = "EAN13"
)

// Overlay layer types. Layers are stamped onto the rendered PDF at physical
// page coordinates and never participate in document flow.
const (
	LayerBarcode = "barcode"
	LayerQRCode  = "qrcode"
	LayerImage   = "image"
	LayerSeal    = "seal"
)

var allowedLayerTypes = map[string]struct{}{
	LayerBarcode: {}, LayerQRCode: {}, LayerImage: {}, LayerSeal: {},
}

var allowedLayerPages = map[string]struct{}{
	"FIRST": {}, "LAST": {}, "ALL": {},
}

const (
	maxLayers                = 100
	minLayerSizeMM           = 5.0
	maxLayerSizeMM           = 200.0
	defaultSealLayerWidthMM  = 42.0
	defaultBarcodeLayerWMM   = 50.0
	defaultBarcodeLayerHMM   = 15.0
	defaultQRCodeLayerSizeMM = 25.0
)

var allowedBarcodeTypes = map[string]struct{}{
	BarcodeCode128: {}, BarcodeCode39: {}, BarcodeEAN13: {},
}

const (
	minBarcodeSizeMM = 5.0
	maxBarcodeSizeMM = 120.0
	// Content ceilings keep barcode PNG generation bounded. Rendered variable
	// values are checked again at render time.
	maxLinearBarcodeContent = 256
	maxQRCodeContent        = 1024
)

// Printer output modes. STANDARD keeps the coloured, styled layout for laser
// and inkjet printers. DOT_MATRIX forces monochrome, high-contrast output that
// survives an impact printer's 1-bit ribbon: no fills, pure black ink, heavier
// rules and a larger minimum type size.
const (
	PrinterTypeStandard  = "STANDARD"
	PrinterTypeDotMatrix = "DOT_MATRIX"
)

var allowedPrinterTypes = map[string]struct{}{
	"": {}, PrinterTypeStandard: {}, PrinterTypeDotMatrix: {},
}

// dotMatrixMinFontPT and dotMatrixMinLineHeight keep impact-printer output
// legible. A 10.5pt glyph rasterises to a thin, smeared shape on a 180/216 DPI
// dot-matrix head, so dot-matrix templates never render below 12pt.
const (
	dotMatrixMinFontPT     = 12.0
	dotMatrixMinLineHeight = 1.4
)

// Page sizes and orientations accepted by the model. The 241X*/381X* codes
// describe the common Chinese continuous (fan-fold) impact-printer paper:
// 241×279 mm full sheet, 241×140 mm two-up ("二等分") and 241×93 mm three-up
// ("三等分"). 381 mm is the wide-carriage equivalent. The page uses the full
// paper width; the preset templates reserve wider side margins for the
// tractor strips. 58MM and 80MM are the thermal receipt-paper widths; they
// render as continuous (long) pages.
var allowedPageSizes = map[string]struct{}{
	"A4": {}, "A5": {}, "A3": {}, "LETTER": {}, "58MM": {}, "80MM": {},
	"40X30": {}, "50X30": {}, "60X40": {}, "70X40": {}, "80X50": {},
	"100X60": {}, "100X80": {}, "100X100": {}, "100X150": {},
	"241X279": {}, "241X140": {}, "241X93": {},
	"381X279": {}, "381X140": {}, "381X93": {},
}

// pageSizeMM holds the physical width/height of every fixed-size page. The
// dimensions are the single source of truth for the CSS @page declaration and
// for bounding seal/layer positions. Fan-fold codes use the full paper width
// (241/381 mm); the built-in impact presets keep wider side margins so the
// content stays inside the tractor/printable limits.
var pageSizeMM = map[string]struct{ Width, Height float64 }{
	"A3":     {297, 420},
	"A4":     {210, 297},
	"A5":     {148, 210},
	"LETTER": {215.9, 279.4},

	"40X30":   {40, 30},
	"50X30":   {50, 30},
	"60X40":   {60, 40},
	"70X40":   {70, 40},
	"80X50":   {80, 50},
	"100X60":  {100, 60},
	"100X80":  {100, 80},
	"100X100": {100, 100},
	"100X150": {100, 150},

	"241X279": {241, 279.4},
	"241X140": {241, 140},
	"241X93":  {241, 93},
	"381X279": {381, 279.4},
	"381X140": {381, 140},
	"381X93":  {381, 93},
}

// continuousPageWidthsMM maps receipt page-size codes to the paper width in
// millimetres. Receipt sizes use a fixed long page height because Chromium
// rejects a CSS `size: <width> auto` declaration.
var continuousPageWidthsMM = map[string]float64{
	"58MM": 58,
	"80MM": 80,
}

// isFormPaperSize reports whether size is a fan-fold impact-printer form. These
// sheets only make sense in their portrait (width × feed-length) orientation.
func isFormPaperSize(size string) bool {
	return strings.HasPrefix(size, "241X") || strings.HasPrefix(size, "381X")
}

// allowedPageSizeList is the stable, human-readable list used in errors.
const allowedPageSizeList = "A3, A4, A5, LETTER, 58MM, 80MM, 40X30, 50X30, 60X40, 70X40, 80X50, 100X60, 100X80, 100X100, 100X150, 241X279, 241X140, 241X93, 381X279, 381X140, 381X93"

var allowedOrientations = map[string]struct{}{
	"PORTRAIT": {}, "LANDSCAPE": {},
}

var allowedAligns = map[string]struct{}{
	"": {}, "left": {}, "center": {}, "right": {}, "justify": {},
}

var allowedFits = map[string]struct{}{
	"": {}, "contain": {}, "cover": {}, "fill": {},
}

var allowedFormats = map[string]struct{}{
	"": {}, "money": {}, "money4": {}, "amount_cn": {},
	"date": {}, "datetime": {}, "upper": {}, "default": {}, "mask": {},
	"number": {},
}

// TemplateModel is the structured page definition stored in model_json.
type TemplateModel struct {
	SchemaVersion int       `json:"schema_version"`
	Page          PageSpec  `json:"page"`
	Theme         ThemeSpec `json:"theme"`
	Blocks        []Block   `json:"blocks"`
	// Seal optionally stamps the uploaded company seal onto the rendered PDF.
	Seal *SealSpec `json:"seal,omitempty"`
	// Layers are absolutely-positioned overlays (seal / barcode / QR / image)
	// stamped onto the rendered PDF after the HTML has been produced. They do
	// not occupy document flow, cannot create blank pages and are drawn above
	// the document content.
	Layers []TemplateLayer `json:"layers,omitempty"`
}

// TemplateLayer is one absolutely-positioned overlay stamped onto the rendered
// PDF. Coordinates and sizes are millimetres from the physical page top-left.
type TemplateLayer struct {
	ID          string  `json:"id,omitempty"`
	Type        string  `json:"type"`           // barcode | qrcode | image | seal
	Page        string  `json:"page,omitempty"` // FIRST | LAST | ALL, default LAST
	X           float64 `json:"x"`              // mm from page top-left
	Y           float64 `json:"y"`
	Width       float64 `json:"width,omitempty"`        // mm; 0 = intrinsic/default
	Height      float64 `json:"height,omitempty"`       // mm; barcode/QR target box, 0 = intrinsic/default
	Content     string  `json:"content,omitempty"`      // barcode/QR text expression, e.g. {{document.no}}
	Source      string  `json:"source,omitempty"`       // image: company.asset.<code>, company.logo, company.seal
	BarcodeType string  `json:"barcode_type,omitempty"` // CODE128/CODE39/EAN13
	// ShowText is accepted for parity with flow barcode blocks; overlay layers
	// do not rasterise a human-readable caption (no server font rasteriser).
	ShowText bool    `json:"show_text,omitempty"`
	Opacity  float64 `json:"opacity,omitempty"` // 0..1 default 1
	// Rotation is the overlay rotation in degrees, -180..180, 0 = upright.
	// It is always passed to pdfcpu so its default diagonal rotation is never
	// applied to square images such as QR codes.
	Rotation float64 `json:"rotation,omitempty"`
}

// SealSpec controls the electronic seal stamp. Coordinates are millimetres from
// the top-left corner of the physical page (not the content area).
type SealSpec struct {
	Enabled bool    `json:"enabled"`
	Page    string  `json:"page,omitempty"` // FIRST / LAST / ALL
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width,omitempty"`
	Opacity float64 `json:"opacity,omitempty"`
}

// PageSpec controls @page size, orientation and margins (millimetres).
type PageSpec struct {
	Size        string `json:"size"`
	Orientation string `json:"orientation"`
	Margin      Margin `json:"margin"`
	// PrinterType selects the output tuning: STANDARD (default) for laser /
	// inkjet or DOT_MATRIX for impact printers. It never changes the paper
	// size; it only changes colours, fills and minimum type size.
	PrinterType string `json:"printer_type,omitempty"`
	// PaperName is the default Windows printer form (e.g. "241*140") used by
	// the server print queue. It is independent of Size: Size controls the PDF
	// page, PaperName selects the physical driver form. An empty value lets
	// the dispatcher match a form from Size.
	PaperName string `json:"paper_name,omitempty"`
	// PrintScale / PrintOffsetX / PrintOffsetY correct the rendered content at
	// print time. They apply to every printer type (laser, inkjet and impact):
	//   transformed = origin + (original - origin) * PrintScale + offset
	// The origin is the page content box's top-left corner (the page margin).
	// Offsets are millimetres and may be negative (left/up).
	PrintScale   float64 `json:"print_scale,omitempty"`
	PrintOffsetX float64 `json:"print_offset_x,omitempty"`
	PrintOffsetY float64 `json:"print_offset_y,omitempty"`
	HeaderHeight float64 `json:"header_height,omitempty"`
	FooterHeight float64 `json:"footer_height,omitempty"`
}

// PrintTransform returns the effective print correction. Scale defaults to 1
// and offsets default to 0; Validate normalises the stored values.
func (p PageSpec) PrintTransform() (scale, offsetX, offsetY float64) {
	scale = p.PrintScale
	if scale == 0 {
		scale = 1
	}
	return scale, p.PrintOffsetX, p.PrintOffsetY
}

// TransformPoint applies the print correction to a page-coordinate point.
func (p PageSpec) TransformPoint(x, y float64) (float64, float64) {
	scale, offsetX, offsetY := p.PrintTransform()
	originX := p.Margin.Left
	originY := p.Margin.Top
	return originX + (x-originX)*scale + offsetX,
		originY + (y-originY)*scale + offsetY
}

// IsDotMatrix reports whether the model targets an impact printer.
func (m *TemplateModel) IsDotMatrix() bool {
	return m != nil && strings.EqualFold(strings.TrimSpace(m.Page.PrinterType), PrinterTypeDotMatrix)
}

// Margin is a four-sided margin in millimetres.
type Margin struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

// ThemeSpec controls body typography and colours.
type ThemeSpec struct {
	FontFamily  string  `json:"font_family"`
	FontSize    float64 `json:"font_size"`
	LineHeight  float64 `json:"line_height"`
	Color       string  `json:"color"`
	AccentColor string  `json:"accent_color"`
}

// TextStyle is the optional style of a text block.
type TextStyle struct {
	FontSize float64 `json:"font_size,omitempty"`
	Bold     bool    `json:"bold,omitempty"`
	Italic   bool    `json:"italic,omitempty"`
	Align    string  `json:"align,omitempty"`
	Color    string  `json:"color,omitempty"`
}

// Column is used by both row blocks (width + blocks) and table blocks
// (field/title/width/align/format). The JSON shape follows docs/05 §2.
type Column struct {
	Width  string  `json:"width,omitempty"`
	Blocks []Block `json:"blocks,omitempty"`

	Field  string `json:"field,omitempty"`
	Title  string `json:"title,omitempty"`
	Align  string `json:"align,omitempty"`
	Format string `json:"format,omitempty"`
}

// SignatureSlot is one side of a signature block.
type SignatureSlot struct {
	Label string `json:"label,omitempty"`
	Image string `json:"image,omitempty"`
}

// Block is a discriminated union. Only the fields relevant to Type are read;
// Validate rejects contradictory/unsupported shapes.
type Block struct {
	Type string `json:"type"`

	// text / watermark / page_number
	Content string     `json:"content,omitempty"`
	Style   *TextStyle `json:"style,omitempty"`
	Text    string     `json:"text,omitempty"`
	Format  string     `json:"format,omitempty"`

	// image
	Source string  `json:"source,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
	Fit    string  `json:"fit,omitempty"`

	// column / row helper. JSON "width" is numeric for images and a CSS
	// length ("18%") for a standalone column block; UnmarshalJSON routes the
	// value to Width or WidthCSS accordingly.
	WidthCSS string `json:"-"`

	// row / column / table / container
	Columns []Column `json:"columns,omitempty"`
	Gap     float64  `json:"gap,omitempty"`
	Align   string   `json:"align,omitempty"`
	Blocks  []Block  `json:"blocks,omitempty"`

	// divider
	Color     string  `json:"color,omitempty"`
	Thickness float64 `json:"thickness,omitempty"`

	// table
	HeaderRepeat bool    `json:"header_repeat,omitempty"`
	RowHeight    float64 `json:"row_height,omitempty"`

	// signature
	Left  *SignatureSlot `json:"left,omitempty"`
	Right *SignatureSlot `json:"right,omitempty"`

	// watermark
	Opacity float64 `json:"opacity,omitempty"`
	Angle   float64 `json:"angle,omitempty"`

	// barcode / qrcode. Width and height are millimetres; content is evaluated
	// with the same {{variable}} syntax as text blocks.
	BarcodeType string `json:"barcode_type,omitempty"`
	ShowText    bool   `json:"show_text,omitempty"`
}

// MarshalJSON emits the column CSS width under the public "width" key so the
// stored/returned model keeps the docs/05 shape after a round trip.
func (b Block) MarshalJSON() ([]byte, error) {
	type plain Block
	p := plain(b)
	if b.Type == BlockColumn && b.WidthCSS != "" {
		p.Width = 0
		p.WidthCSS = ""
		raw, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, err
		}
		width, err := json.Marshal(b.WidthCSS)
		if err != nil {
			return nil, err
		}
		fields["width"] = width
		return json.Marshal(fields)
	}
	return json.Marshal(p)
}

// UnmarshalJSON accepts image width as a number and column width as a CSS
// length string while keeping a single "width" key in the public model.
func (b *Block) UnmarshalJSON(data []byte) error {
	type plain Block
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	widthRaw, hasWidth := raw["width"]
	cssRaw, hasCSS := raw["width_css"]
	delete(raw, "width")
	delete(raw, "width_css")
	rest, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	var p plain
	if err := json.Unmarshal(rest, &p); err != nil {
		return err
	}
	*b = Block(p)
	if hasWidth && len(widthRaw) > 0 && string(widthRaw) != "null" {
		var num float64
		if err := json.Unmarshal(widthRaw, &num); err == nil {
			b.Width = num
		} else {
			var s string
			if err := json.Unmarshal(widthRaw, &s); err != nil {
				return fmt.Errorf("block width must be a number or CSS length string")
			}
			b.WidthCSS = s
		}
	}
	if hasCSS && b.WidthCSS == "" && len(cssRaw) > 0 {
		var s string
		if err := json.Unmarshal(cssRaw, &s); err != nil {
			return fmt.Errorf("block width_css must be a string")
		}
		b.WidthCSS = s
	}
	return nil
}

var (
	cssColorRE   = regexp.MustCompile(`^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?([0-9a-fA-F]{2})?$`)
	cssLengthRE  = regexp.MustCompile(`^\d+(\.\d+)?(%|mm|cm|in|px)?$`)
	cssFontRE    = regexp.MustCompile(`^[\p{L}\p{N} ,"'-]+$`)
	variableRE   = regexp.MustCompile(`^[a-z_]+(\.[a-z_]+)*$`)
	filterNameRE = regexp.MustCompile(`^[a-z_]+$`)
	// companyAssetRE matches the dynamic image variable company.asset.<code>.
	// Codes are normalized to lowercase by the company API; digits are allowed.
	companyAssetRE = regexp.MustCompile(`^company\.asset\.[a-z0-9_]{1,32}$`)
)

const (
	maxBlocks       = 2000
	maxBlockDepth   = 20
	maxTextLen      = 10000
	maxWatermarkLen = 200
)

// Validate checks the model against the supported schema. It is called when a
// template is saved and again before rendering.
func (m *TemplateModel) Validate() error {
	if m == nil {
		return fmt.Errorf("template model is required")
	}
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("schema_version must be %d, got %d", SchemaVersion, m.SchemaVersion)
	}
	size := strings.ToUpper(strings.TrimSpace(m.Page.Size))
	if size == "" {
		m.Page.Size = "A4"
		size = "A4"
	}
	m.Page.Size = size
	if _, ok := allowedPageSizes[size]; !ok {
		return fmt.Errorf("page.size must be one of %s", allowedPageSizeList)
	}
	orient := strings.ToUpper(strings.TrimSpace(m.Page.Orientation))
	if orient == "" {
		m.Page.Orientation = "PORTRAIT"
		orient = "PORTRAIT"
	}
	if _, ok := allowedOrientations[orient]; !ok {
		return fmt.Errorf("page.orientation must be PORTRAIT or LANDSCAPE")
	}
	// Fan-fold impact paper is fed along its fixed width, so landscape would
	// silently rotate the sheet and no longer match the form loaded in the
	// printer. Normalise these sizes to portrait instead of rejecting old
	// templates.
	if isFormPaperSize(size) {
		orient = "PORTRAIT"
	}
	m.Page.Orientation = orient
	printerType := strings.ToUpper(strings.TrimSpace(m.Page.PrinterType))
	if printerType == "" {
		printerType = PrinterTypeStandard
	}
	if _, ok := allowedPrinterTypes[printerType]; !ok {
		return fmt.Errorf("page.printer_type must be STANDARD or DOT_MATRIX")
	}
	m.Page.PrinterType = printerType
	paperName := strings.TrimSpace(m.Page.PaperName)
	if len(paperName) > 128 {
		return fmt.Errorf("page.paper_name must be at most 128 characters")
	}
	for _, character := range paperName {
		if unicode.IsControl(character) {
			return fmt.Errorf("page.paper_name contains invalid control characters")
		}
	}
	m.Page.PaperName = paperName
	if m.Page.PrintScale == 0 {
		m.Page.PrintScale = 1
	}
	if m.Page.PrintScale < 0.5 || m.Page.PrintScale > 2 {
		return fmt.Errorf("page.print_scale must be between 0.5 and 2")
	}
	if m.Page.PrintOffsetX < -200 || m.Page.PrintOffsetX > 200 {
		return fmt.Errorf("page.print_offset_x must be between -200 and 200 mm")
	}
	if m.Page.PrintOffsetY < -200 || m.Page.PrintOffsetY > 200 {
		return fmt.Errorf("page.print_offset_y must be between -200 and 200 mm")
	}
	if err := validateMargin(m.Page.Margin); err != nil {
		return err
	}
	if err := validateSeal(m.Seal, m.Page); err != nil {
		return err
	}
	if err := validateLayers(m.Layers, m.Page); err != nil {
		return err
	}
	if m.Theme.FontSize == 0 {
		m.Theme.FontSize = 10.5
	}
	if m.Theme.FontSize < 5 || m.Theme.FontSize > 72 {
		return fmt.Errorf("theme.font_size must be between 5 and 72")
	}
	if m.Theme.LineHeight == 0 {
		m.Theme.LineHeight = 1.5
	}
	if m.Theme.LineHeight < 1 || m.Theme.LineHeight > 3 {
		return fmt.Errorf("theme.line_height must be between 1 and 3")
	}
	if strings.TrimSpace(m.Theme.FontFamily) == "" {
		m.Theme.FontFamily = `"Noto Sans CJK SC", "Microsoft YaHei", "Source Han Sans SC", sans-serif`
	}
	if !cssFontRE.MatchString(m.Theme.FontFamily) {
		return fmt.Errorf("theme.font_family contains unsupported characters")
	}
	if m.Theme.Color == "" {
		m.Theme.Color = "#1f2328"
	}
	if !cssColorRE.MatchString(m.Theme.Color) {
		return fmt.Errorf("theme.color must be a hex colour")
	}
	if m.Theme.AccentColor == "" {
		m.Theme.AccentColor = "#1a5fb4"
	}
	if !cssColorRE.MatchString(m.Theme.AccentColor) {
		return fmt.Errorf("theme.accent_color must be a hex colour")
	}
	if len(m.Blocks) == 0 {
		return fmt.Errorf("template must contain at least one block")
	}
	count := 0
	if err := validateBlocks(m.Blocks, 1, &count); err != nil {
		return err
	}
	return nil
}

func validateSeal(seal *SealSpec, page PageSpec) error {
	if seal == nil {
		return nil
	}
	seal.Page = strings.ToUpper(strings.TrimSpace(seal.Page))
	if seal.Page == "" {
		seal.Page = "LAST"
	}
	if seal.Page != "FIRST" && seal.Page != "LAST" && seal.Page != "ALL" {
		return fmt.Errorf("seal.page must be FIRST, LAST or ALL")
	}
	if seal.Width == 0 {
		seal.Width = 40
	}
	if seal.Width < 5 || seal.Width > 120 {
		return fmt.Errorf("seal.width must be between 5 and 120 mm")
	}
	if seal.Opacity == 0 {
		seal.Opacity = 0.9
	}
	if seal.Opacity < 0.1 || seal.Opacity > 1 {
		return fmt.Errorf("seal.opacity must be between 0.1 and 1")
	}
	widthMM, heightMM := pageDimensionsMM(page.Size, page.Orientation)
	if seal.X < 0 || seal.Y < 0 || seal.X+seal.Width > widthMM || seal.Y > heightMM {
		return fmt.Errorf("seal position is outside the %s page", page.Size)
	}
	return nil
}

// validateLayers checks every overlay layer and applies its defaults in place.
// Legacy Seal and flow barcode/QR blocks are validated separately and keep
// working unchanged.
func validateLayers(layers []TemplateLayer, page PageSpec) error {
	if len(layers) == 0 {
		return nil
	}
	if len(layers) > maxLayers {
		return fmt.Errorf("template has more than %d overlay layers", maxLayers)
	}
	widthMM, heightMM := pageDimensionsMM(page.Size, page.Orientation)
	for i := range layers {
		if err := validateLayer(&layers[i], page, widthMM, heightMM); err != nil {
			return fmt.Errorf("layers[%d]: %w", i, err)
		}
	}
	return nil
}

func validateLayer(l *TemplateLayer, page PageSpec, widthMM, heightMM float64) error {
	l.Type = strings.ToLower(strings.TrimSpace(l.Type))
	if _, ok := allowedLayerTypes[l.Type]; !ok {
		return fmt.Errorf("type must be barcode, qrcode, image or seal")
	}
	l.Page = strings.ToUpper(strings.TrimSpace(l.Page))
	if l.Page == "" {
		l.Page = "LAST"
	}
	if _, ok := allowedLayerPages[l.Page]; !ok {
		return fmt.Errorf("page must be FIRST, LAST or ALL")
	}
	l.ID = strings.TrimSpace(l.ID)
	l.Source = strings.TrimSpace(l.Source)
	l.BarcodeType = strings.ToUpper(strings.TrimSpace(l.BarcodeType))

	switch l.Type {
	case LayerBarcode:
		if strings.TrimSpace(l.Content) == "" {
			return fmt.Errorf("barcode layer requires content")
		}
		if len(l.Content) > maxLinearBarcodeContent {
			return fmt.Errorf("barcode content is longer than %d characters", maxLinearBarcodeContent)
		}
		if l.BarcodeType == "" {
			l.BarcodeType = BarcodeCode128
		}
		if _, ok := allowedBarcodeTypes[l.BarcodeType]; !ok {
			return fmt.Errorf("barcode_type must be CODE128, CODE39 or EAN13")
		}
		if err := validateTextExpr(l.Content); err != nil {
			return err
		}
		if l.Width == 0 {
			l.Width = defaultBarcodeLayerWMM
		}
		if l.Height == 0 {
			l.Height = defaultBarcodeLayerHMM
		}
	case LayerQRCode:
		if strings.TrimSpace(l.Content) == "" {
			return fmt.Errorf("qrcode layer requires content")
		}
		if len(l.Content) > maxQRCodeContent {
			return fmt.Errorf("qrcode content is longer than %d characters", maxQRCodeContent)
		}
		if err := validateTextExpr(l.Content); err != nil {
			return err
		}
		if l.Width == 0 {
			l.Width = defaultQRCodeLayerSizeMM
		}
		if l.Height == 0 {
			l.Height = l.Width
		}
	case LayerImage:
		if l.Source == "" {
			return fmt.Errorf("image layer requires source")
		}
		if err := validateImageSourceExpr(l.Source); err != nil {
			return err
		}
	case LayerSeal:
		// The seal layer always uses the uploaded company seal; any source is
		// ignored rather than treated as a configuration error.
		l.Source = ""
		if l.Width == 0 {
			l.Width = defaultSealLayerWidthMM
		}
	}

	if l.X < 0 || l.Y < 0 {
		return fmt.Errorf("position must not be negative")
	}
	if l.X > widthMM || l.Y > heightMM {
		return fmt.Errorf("position is outside the %s page", page.Size)
	}
	if l.Width < 0 || l.Height < 0 {
		return fmt.Errorf("width/height must not be negative")
	}
	if l.Width != 0 && (l.Width < minLayerSizeMM || l.Width > maxLayerSizeMM) {
		return fmt.Errorf("width must be between 5 and 200 mm")
	}
	if l.Height != 0 && (l.Height < minLayerSizeMM || l.Height > maxLayerSizeMM) {
		return fmt.Errorf("height must be between 5 and 200 mm")
	}
	if l.Width > 0 && l.X+l.Width > widthMM {
		return fmt.Errorf("layer extends beyond the %s page width", page.Size)
	}
	if l.Height > 0 && l.Y+l.Height > heightMM {
		return fmt.Errorf("layer extends beyond the %s page height", page.Size)
	}
	if l.Opacity == 0 {
		l.Opacity = 1
	}
	if l.Opacity < 0 || l.Opacity > 1 {
		return fmt.Errorf("opacity must be between 0 and 1")
	}
	if l.Rotation < -180 || l.Rotation > 180 {
		return fmt.Errorf("旋转角度必须在 -180 到 180 度之间")
	}
	return nil
}

func pageDimensionsMM(size, orientation string) (float64, float64) {
	normalized := strings.ToUpper(strings.TrimSpace(size))
	width, height := 210.0, 297.0
	if dims, ok := pageSizeMM[normalized]; ok {
		width, height = dims.Width, dims.Height
	} else {
		switch normalized {
		case "58MM":
			width, height = 58, 300
		case "80MM":
			width, height = 80, 300
		}
	}
	// Fan-fold forms keep their feed orientation; rotating them would no
	// longer match the paper loaded in the printer.
	if !isFormPaperSize(normalized) &&
		strings.EqualFold(strings.TrimSpace(orientation), "LANDSCAPE") && width < height {
		width, height = height, width
	}
	return width, height
}

func validateMargin(m Margin) error {
	for name, v := range map[string]float64{"top": m.Top, "right": m.Right, "bottom": m.Bottom, "left": m.Left} {
		if v < 0 || v > 100 {
			return fmt.Errorf("page.margin.%s must be between 0 and 100 mm", name)
		}
	}
	return nil
}

func validateBlocks(blocks []Block, depth int, count *int) error {
	if depth > maxBlockDepth {
		return fmt.Errorf("blocks are nested deeper than %d levels", maxBlockDepth)
	}
	for i := range blocks {
		*count = *count + 1
		if *count > maxBlocks {
			return fmt.Errorf("template has more than %d blocks", maxBlocks)
		}
		if err := validateBlock(&blocks[i], depth, count); err != nil {
			return err
		}
	}
	return nil
}

func validateBlock(b *Block, depth int, count *int) error {
	b.Type = strings.ToLower(strings.TrimSpace(b.Type))
	switch b.Type {
	case BlockHeader, BlockBody, BlockFooter:
		if len(b.Blocks) == 0 {
			return fmt.Errorf("%s block must contain child blocks", b.Type)
		}
		return validateBlocks(b.Blocks, depth+1, count)
	case BlockText:
		if len(b.Content) > maxTextLen {
			return fmt.Errorf("text block content is longer than %d characters", maxTextLen)
		}
		if err := validateTextExpr(b.Content); err != nil {
			return err
		}
		return validateTextStyle(b.Style)
	case BlockImage:
		if strings.TrimSpace(b.Source) == "" {
			return fmt.Errorf("image block requires source")
		}
		if err := validateImageSourceExpr(b.Source); err != nil {
			return err
		}
		if b.Width < 0 || b.Height < 0 || b.Width > 500 || b.Height > 500 {
			return fmt.Errorf("image width/height must be between 0 and 500")
		}
		if _, ok := allowedFits[b.Fit]; !ok {
			return fmt.Errorf("image.fit must be contain, cover or fill")
		}
		return nil
	case BlockRow:
		if len(b.Columns) == 0 {
			return fmt.Errorf("row block requires columns")
		}
		if b.Gap < 0 || b.Gap > 100 {
			return fmt.Errorf("row gap must be between 0 and 100")
		}
		if _, ok := allowedAligns[b.Align]; !ok {
			return fmt.Errorf("row align must be left, center, right or justify")
		}
		for i := range b.Columns {
			if err := validateWidth(b.Columns[i].Width); err != nil {
				return fmt.Errorf("row columns[%d].width: %w", i, err)
			}
			if len(b.Columns[i].Blocks) == 0 {
				return fmt.Errorf("row columns[%d] must contain blocks", i)
			}
			if err := validateBlocks(b.Columns[i].Blocks, depth+1, count); err != nil {
				return err
			}
		}
		return nil
	case BlockColumn:
		if len(b.Blocks) == 0 {
			return fmt.Errorf("column block must contain blocks")
		}
		if err := validateWidth(b.WidthCSS); err != nil {
			return fmt.Errorf("column.width: %w", err)
		}
		return validateBlocks(b.Blocks, depth+1, count)
	case BlockSpacer:
		if b.Height < 0 || b.Height > 500 {
			return fmt.Errorf("spacer height must be between 0 and 500")
		}
		return nil
	case BlockDivider:
		if b.Color != "" && !cssColorRE.MatchString(b.Color) {
			return fmt.Errorf("divider color must be a hex colour")
		}
		if b.Thickness < 0 || b.Thickness > 10 {
			return fmt.Errorf("divider thickness must be between 0 and 10")
		}
		return nil
	case BlockTable:
		if strings.TrimSpace(b.Source) == "" {
			return fmt.Errorf("table block requires source")
		}
		source := strings.TrimSpace(b.Source)
		if _, ok := tableSources[source]; !ok {
			return fmt.Errorf("table source %q is not supported", b.Source)
		}
		registry := lineFieldRegistry
		if source == TableSourceStatementLines {
			registry = statementLinesFieldRegistry
		}
		if len(b.Columns) == 0 {
			return fmt.Errorf("table block requires columns")
		}
		for i := range b.Columns {
			col := &b.Columns[i]
			if strings.TrimSpace(col.Field) == "" {
				return fmt.Errorf("table columns[%d].field is required", i)
			}
			label, ok := registry[col.Field]
			if !ok {
				return fmt.Errorf("unknown table field %q", col.Field)
			}
			if strings.TrimSpace(col.Title) == "" {
				col.Title = label
			}
			if err := validateWidth(col.Width); err != nil {
				return fmt.Errorf("table columns[%d].width: %w", i, err)
			}
			if _, ok := allowedAligns[col.Align]; !ok {
				return fmt.Errorf("table columns[%d].align must be left, center, right or justify", i)
			}
			if _, ok := allowedFormats[col.Format]; !ok {
				return fmt.Errorf("table columns[%d].format %q is not supported", i, col.Format)
			}
		}
		if b.RowHeight < 0 || b.RowHeight > 100 {
			return fmt.Errorf("table row_height must be between 0 and 100")
		}
		return nil
	case BlockSignature:
		if b.Height < 0 || b.Height > 500 {
			return fmt.Errorf("signature height must be between 0 and 500")
		}
		for _, slot := range []*SignatureSlot{b.Left, b.Right} {
			if slot == nil {
				continue
			}
			if len(slot.Label) > 200 {
				return fmt.Errorf("signature label is too long")
			}
			if err := validateTextExpr(slot.Label); err != nil {
				return err
			}
			if err := validateImageSourceExpr(slot.Image); err != nil {
				return err
			}
		}
		return nil
	case BlockPageNumber:
		if len(b.Format) > maxTextLen {
			return fmt.Errorf("page_number format is too long")
		}
		return validateTextExpr(b.Format)
	case BlockWatermark:
		if strings.TrimSpace(b.Text) == "" {
			return fmt.Errorf("watermark block requires text")
		}
		if len(b.Text) > maxWatermarkLen {
			return fmt.Errorf("watermark text is longer than %d characters", maxWatermarkLen)
		}
		if b.Opacity < 0 || b.Opacity > 1 {
			return fmt.Errorf("watermark opacity must be between 0 and 1")
		}
		if b.Angle < -360 || b.Angle > 360 {
			return fmt.Errorf("watermark angle must be between -360 and 360")
		}
		return validateTextExpr(b.Text)
	case BlockBarcode:
		return validateBarcodeBlock(b, false)
	case BlockQRCode:
		return validateBarcodeBlock(b, true)
	case BlockPageBreak:
		return nil
	default:
		return fmt.Errorf("unsupported block type %q", b.Type)
	}
}

// validateBarcodeBlock applies the shared barcode/QR rules. QR ignores the
// symbology and human-readable text fields.
func validateBarcodeBlock(b *Block, qr bool) error {
	if strings.TrimSpace(b.Content) == "" {
		return fmt.Errorf("%s block requires content", b.Type)
	}
	if qr {
		if len(b.Content) > maxQRCodeContent {
			return fmt.Errorf("qrcode content is longer than %d characters", maxQRCodeContent)
		}
	} else {
		if len(b.Content) > maxLinearBarcodeContent {
			return fmt.Errorf("barcode content is longer than %d characters", maxLinearBarcodeContent)
		}
		b.BarcodeType = strings.ToUpper(strings.TrimSpace(b.BarcodeType))
		if b.BarcodeType == "" {
			b.BarcodeType = BarcodeCode128
		}
		if _, ok := allowedBarcodeTypes[b.BarcodeType]; !ok {
			return fmt.Errorf("barcode_type must be CODE128, CODE39 or EAN13")
		}
	}
	if err := validateTextExpr(b.Content); err != nil {
		return err
	}
	if b.Width == 0 {
		if qr {
			b.Width = 25
		} else {
			b.Width = 50
		}
	}
	if b.Height == 0 {
		if qr {
			b.Height = b.Width
		} else {
			b.Height = 15
		}
	}
	if b.Width < minBarcodeSizeMM || b.Width > maxBarcodeSizeMM {
		return fmt.Errorf("%s width must be between 5 and 120 mm", b.Type)
	}
	if b.Height < minBarcodeSizeMM || b.Height > maxBarcodeSizeMM {
		return fmt.Errorf("%s height must be between 5 and 120 mm", b.Type)
	}
	return nil
}

func validateTextStyle(s *TextStyle) error {
	if s == nil {
		return nil
	}
	if s.FontSize < 0 || s.FontSize > 72 {
		return fmt.Errorf("text style font_size must be between 0 and 72")
	}
	if _, ok := allowedAligns[s.Align]; !ok {
		return fmt.Errorf("text style align must be left, center, right or justify")
	}
	if s.Color != "" && !cssColorRE.MatchString(s.Color) {
		return fmt.Errorf("text style color must be a hex colour")
	}
	return nil
}

func validateWidth(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if !cssLengthRE.MatchString(raw) {
		return fmt.Errorf("%q is not a supported CSS length", raw)
	}
	return nil
}

// validateImageSourceExpr accepts a registry variable path or a data URI.
// Arbitrary file paths and network URLs are rejected so a template can never
// read local files or fetch remote content.
func validateImageSourceExpr(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if isDataImage(raw) {
		return nil
	}
	path := strings.TrimPrefix(raw, ".")
	if companyAssetRE.MatchString(path) {
		return nil
	}
	if !variableRE.MatchString(path) {
		return fmt.Errorf("image source must be a data URI or a registered variable")
	}
	if _, ok := variableRegistry[path]; !ok {
		return fmt.Errorf("unknown image variable %q", path)
	}
	return nil
}

// validateTextExpr validates every {{path | filter}} expression in content.
func validateTextExpr(content string) error {
	exprs, err := parseTextExpressions(content)
	if err != nil {
		return err
	}
	for _, e := range exprs {
		if _, ok := variableRegistry[e.Path]; !ok {
			return fmt.Errorf("unknown template variable %q", e.Path)
		}
		for _, f := range e.Filters {
			if _, ok := allowedFilters[f.Name]; !ok {
				return fmt.Errorf("unknown template filter %q", f.Name)
			}
			if f.Name == "default" && strings.TrimSpace(f.Arg) == "" {
				return fmt.Errorf("filter default requires a fallback value")
			}
			if f.Name != "default" && strings.TrimSpace(f.Arg) != "" {
				return fmt.Errorf("filter %s does not accept an argument", f.Name)
			}
		}
	}
	return nil
}
