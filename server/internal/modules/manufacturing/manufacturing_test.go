package manufacturing

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func decOf(raw string) decimal.Decimal {
	value, err := decimal.NewFromString(raw)
	if err != nil {
		panic(err)
	}
	return value
}

func TestRequiredQuantity(t *testing.T) {
	tests := []struct {
		name      string
		qtyPer    string
		planned   string
		baseQty   string
		scrapRate string
		want      string
	}{
		{"base one no scrap", "1", "10", "1", "0", "10"},
		{"scrap two percent", "1", "500", "1", "0.02", "510"},
		{"base batch", "2", "5", "1", "0", "10"},
		{"base qty two", "1", "10", "2", "0", "5"},
		{"fractional", "0.5", "3", "1", "0", "1.5"},
		{"zero base", "1", "10", "0", "0", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RequiredQuantity(decOf(tt.qtyPer), decOf(tt.planned), decOf(tt.baseQty), decOf(tt.scrapRate))
			if !got.Equal(decOf(tt.want)) {
				t.Fatalf("RequiredQuantity() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestOperationCost(t *testing.T) {
	tests := []struct {
		name         string
		mode         string
		setup        string
		run          string
		rate         string
		qty          string
		setupCharged bool
		want         string
	}{
		{"time with setup", CostModeTime, "10", "2", "0.5", "10", false, "15"},
		{"time without setup", CostModeTime, "10", "2", "0.5", "10", true, "10"},
		{"piece", CostModePiece, "0", "0", "3", "10", false, "30"},
		{"fixed first report", CostModeFixed, "0", "0", "50", "10", false, "50"},
		{"fixed already charged", CostModeFixed, "0", "0", "50", "10", true, "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := OperationCost(tt.mode, decOf(tt.setup), decOf(tt.run), decOf(tt.rate), decOf(tt.qty), tt.setupCharged)
			if !got.Equal(decOf(tt.want)) {
				t.Fatalf("OperationCost() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestCompletionAllocation(t *testing.T) {
	tests := []struct {
		name            string
		total           string
		posted          string
		planned         string
		completedBefore string
		quantity        string
		wantUnit        string
		wantPosted      string
	}{
		{"non-final uses planned quantity", "100", "0", "10", "0", "4", "10", "40"},
		{"final absorbs remainder", "112", "40", "10", "4", "6", "12", "72"},
		{"single full receipt", "112", "0", "10", "0", "10", "11.2", "112"},
		{"rounding stays on planned cost", "100", "0", "3", "0", "1", "33.333333", "33.3333"},
		{"negative remainder clamps to zero", "50", "60", "10", "9", "1", "0", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unit, posted := completionAllocation(decOf(tt.total), decOf(tt.posted),
				decOf(tt.planned), decOf(tt.completedBefore), decOf(tt.quantity))
			if !unit.Equal(decOf(tt.wantUnit)) {
				t.Fatalf("unit cost = %s, want %s", unit, tt.wantUnit)
			}
			if !posted.Equal(decOf(tt.wantPosted)) {
				t.Fatalf("posted cost = %s, want %s", posted, tt.wantPosted)
			}
		})
	}
}

func TestProductionDocTypeName(t *testing.T) {
	cases := map[string]string{
		DocTypeProductionIssue:   "生产领料",
		DocTypeProductionReturn:  "生产退料",
		DocTypeProductionReceipt: "完工入库",
		"OTHER":                  "OTHER",
	}
	for input, want := range cases {
		if got := productionDocTypeName(input); got != want {
			t.Fatalf("productionDocTypeName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLogoValidation(t *testing.T) {
	// 1x1 transparent PNG.
	const png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	if !validLogoDataURI(png) {
		t.Fatalf("valid PNG data URI rejected")
	}
	cases := []string{
		"",
		"logo.png",
		"data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=",
		"data:text/plain;base64,SGVsbG8=",
		"data:image/png;base64,***",
		"data:image/png;base64," + strings.Repeat("A", maxLogoBytes*4/3+20),
	}
	for _, value := range cases {
		if validLogoDataURI(value) {
			t.Fatalf("invalid logo accepted: %.40q", value)
		}
	}
	if err := validateCustomFields(map[string]any{"laser_text": "A 公司"}); err != nil {
		t.Fatalf("laser_text rejected: %v", err)
	}
	if err := validateCustomFields(map[string]any{"laser_text": strings.Repeat("字", 201)}); err == nil {
		t.Fatalf("long laser_text accepted")
	}
	if err := validateCustomFields(map[string]any{"logo_file": "nope"}); err == nil {
		t.Fatalf("invalid logo_file accepted")
	}
	if err := validateCustomFields(map[string]any{"logo_file": png}); err != nil {
		t.Fatalf("valid logo rejected: %v", err)
	}
}
