package printing

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

var (
	cnDigits   = [10]string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}
	cnUnits    = [4]string{"", "拾", "佰", "仟"}
	cnBigUnits = [4]string{"", "万", "亿", "万亿"}
	cnPowers   = [4]int64{1000, 100, 10, 1}
)

// AmountCN renders a decimal value as Chinese RMB uppercase (docs/05 §11.1).
// A masked value renders as "***"; an empty/unparseable value renders as "".
func AmountCN(value any) string {
	if isMasked(value) {
		return MaskedText
	}
	d, ok := toDecimal(value)
	if !ok {
		return ""
	}
	return amountCN(d)
}

func amountCN(d decimal.Decimal) string {
	d = d.Round(2)
	negative := d.IsNegative()
	if negative {
		d = d.Abs()
	}
	intPart := d.IntPart()
	fraction := d.Sub(decimal.NewFromInt(intPart)).Mul(decimal.NewFromInt(100)).IntPart()
	cents := int(fraction)
	jiao := cents / 10
	fen := cents % 10

	var out string
	switch {
	case cents == 0:
		if intPart == 0 {
			out = "零元整"
		} else {
			out = cnInteger(intPart) + "元整"
		}
	case intPart > 0:
		out = cnInteger(intPart) + "元"
		if jiao == 0 {
			out += "零" + cnDigits[fen] + "分"
		} else {
			out += cnDigits[jiao] + "角"
			if fen > 0 {
				out += cnDigits[fen] + "分"
			} else {
				out += "整"
			}
		}
	default: // integer part is zero
		if jiao > 0 {
			out = cnDigits[jiao] + "角"
			if fen > 0 {
				out += cnDigits[fen] + "分"
			} else {
				out += "整"
			}
		} else {
			out = cnDigits[fen] + "分"
		}
	}
	if negative && out != "零元整" {
		out = "负" + out
	}
	return out
}

// cnInteger converts a non-negative integer into Chinese numerals with 万/亿
// section units. Groups of four are read from the highest section down, with
// consecutive zero sections collapsed into one 零.
func cnInteger(n int64) string {
	if n == 0 {
		return "零"
	}
	var groups []int64
	for n > 0 {
		groups = append(groups, n%10000)
		n /= 10000
	}
	var b strings.Builder
	needZero := false
	for i := len(groups) - 1; i >= 0; i-- {
		g := groups[i]
		if g == 0 {
			if b.Len() > 0 {
				needZero = true
			}
			continue
		}
		if b.Len() > 0 && (needZero || g < 1000) {
			if !strings.HasSuffix(b.String(), "零") {
				b.WriteString("零")
			}
		}
		b.WriteString(cnFour(g))
		if i < len(cnBigUnits) {
			b.WriteString(cnBigUnits[i])
		}
		needZero = false
	}
	return b.String()
}

// cnFour converts one 0-9999 group. Internal zeros collapse to a single 零 and
// trailing zeros are dropped.
func cnFour(n int64) string {
	var b strings.Builder
	zeroPending := false
	for i := 0; i < 4; i++ {
		digit := (n / cnPowers[i]) % 10
		if digit == 0 {
			if b.Len() > 0 {
				zeroPending = true
			}
			continue
		}
		if zeroPending {
			b.WriteString("零")
			zeroPending = false
		}
		b.WriteString(cnDigits[digit])
		b.WriteString(cnUnits[3-i])
	}
	return b.String()
}

// FormatQuantity renders a quantity without trailing decimal zeros, so a
// receipt shows "10" rather than "10.000000". Masked values render as "***".
func FormatQuantity(value any) string {
	if isMasked(value) {
		return MaskedText
	}
	d, ok := toDecimal(value)
	if !ok {
		return ""
	}
	return d.String()
}

// FormatMoney renders a value with thousands separators and fixed decimals.
func FormatMoney(value any, scale int32) string {
	if isMasked(value) {
		return MaskedText
	}
	d, ok := toDecimal(value)
	if !ok {
		return ""
	}
	return formatMoneyDecimal(d, scale)
}

func formatMoneyDecimal(d decimal.Decimal, scale int32) string {
	negative := d.IsNegative()
	s := d.Abs().Round(scale).StringFixed(scale)
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if scale > 0 {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	out := b.String()
	if negative && !d.Round(scale).IsZero() {
		out = "-" + out
	}
	return out
}

// FormatDate renders an ISO date/datetime string (or time.Time) as yyyy-MM-dd.
func FormatDate(value any) string {
	if isMasked(value) {
		return MaskedText
	}
	if t, ok := value.(time.Time); ok {
		return t.UTC().Format("2006-01-02")
	}
	s, ok := value.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[:10]
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC().Format("2006-01-02")
	}
	if t, err := time.Parse("2006-01-02 15:04:05", s); err == nil {
		return t.Format("2006-01-02")
	}
	return s
}

// FormatDateTime renders an ISO value as yyyy-MM-dd HH:mm.
func FormatDateTime(value any) string {
	if isMasked(value) {
		return MaskedText
	}
	if t, ok := value.(time.Time); ok {
		return t.UTC().Format("2006-01-02 15:04")
	}
	s, ok := value.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC().Format("2006-01-02 15:04")
	}
	if t, err := time.Parse("2006-01-02 15:04:05", s); err == nil {
		return t.Format("2006-01-02 15:04")
	}
	return s
}

// DefaultValue returns fallback when value is nil or an empty string.
func DefaultValue(fallback string, value any) string {
	if value == nil {
		return fallback
	}
	if isMasked(value) {
		return MaskedText
	}
	s := fmt.Sprint(value)
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

// MaskValue always renders the masking placeholder.
func MaskValue(any) string { return MaskedText }

func toDecimal(value any) (decimal.Decimal, bool) {
	switch v := value.(type) {
	case decimal.Decimal:
		return v, true
	case *decimal.Decimal:
		if v == nil {
			return decimal.Zero, false
		}
		return *v, true
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return decimal.Zero, false
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return decimal.Zero, false
		}
		return d, true
	case int:
		return decimal.NewFromInt(int64(v)), true
	case int64:
		return decimal.NewFromInt(v), true
	case int32:
		return decimal.NewFromInt(int64(v)), true
	case float64:
		// Values from JSON are never numeric in the print context, but accepting
		// them here keeps the renderer robust. Accounting math never uses float.
		return decimal.NewFromFloat(v), true
	default:
		s := strings.TrimSpace(fmt.Sprint(value))
		if s == "" {
			return decimal.Zero, false
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return decimal.Zero, false
		}
		return d, true
	}
}
