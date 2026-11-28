package printing

import "testing"

func TestAmountCN(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"0", "零元整"},
		{"0.00", "零元整"},
		{"0.01", "壹分"},
		{"0.05", "伍分"},
		{"0.10", "壹角整"},
		{"0.11", "壹角壹分"},
		{"0.50", "伍角整"},
		{"1", "壹元整"},
		{"1.05", "壹元零伍分"},
		{"1.50", "壹元伍角整"},
		{"10", "壹拾元整"},
		{"10.05", "壹拾元零伍分"},
		{"101", "壹佰零壹元整"},
		{"1001", "壹仟零壹元整"},
		{"1010", "壹仟零壹拾元整"},
		{"1234.50", "壹仟贰佰叁拾肆元伍角整"},
		{"1234.56", "壹仟贰佰叁拾肆元伍角陆分"},
		{"10000", "壹万元整"},
		{"10001", "壹万零壹元整"},
		{"100000", "壹拾万元整"},
		{"1000001", "壹佰万零壹元整"},
		{"1001001", "壹佰万壹仟零壹元整"},
		{"10000000", "壹仟万元整"},
		{"10000010", "壹仟万零壹拾元整"},
		{"100000001", "壹亿零壹元整"},
		{"110000000", "壹亿壹仟万元整"},
		{"-1234.50", "负壹仟贰佰叁拾肆元伍角整"},
		{"-0.01", "负壹分"},
		{"-0.00", "零元整"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := AmountCN(tt.in); got != tt.want {
				t.Fatalf("AmountCN(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
	if got := AmountCN("not-a-number"); got != "" {
		t.Fatalf("invalid amount = %q, want empty", got)
	}
	if got := AmountCN(maskedSentinel); got != MaskedText {
		t.Fatalf("masked amount = %q, want %q", got, MaskedText)
	}
}

func TestFormatMoney(t *testing.T) {
	tests := []struct {
		in    string
		scale int32
		want  string
	}{
		{"1234.5", 2, "1,234.50"},
		{"-1234.5", 2, "-1,234.50"},
		{"0.5", 2, "0.50"},
		{"-0.001", 2, "0.00"},
		{"1234567.8912", 4, "1,234,567.8912"},
		{"0", 2, "0.00"},
	}
	for _, tt := range tests {
		if got := FormatMoney(tt.in, tt.scale); got != tt.want {
			t.Fatalf("FormatMoney(%q,%d) = %q, want %q", tt.in, tt.scale, got, tt.want)
		}
	}
	if got := FormatMoney(maskedSentinel, 2); got != MaskedText {
		t.Fatalf("masked money = %q", got)
	}
}

func TestFormatQuantity(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"10.000000", "10"},
		{"1.500000", "1.5"},
		{"0.250000", "0.25"},
		{"-2.000000", "-2"},
		{"0", "0"},
	}
	for _, tt := range tests {
		if got := FormatQuantity(tt.in); got != tt.want {
			t.Fatalf("FormatQuantity(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	if got := FormatQuantity("not-a-number"); got != "" {
		t.Fatalf("invalid quantity = %q, want empty", got)
	}
	if got := FormatQuantity(maskedSentinel); got != MaskedText {
		t.Fatalf("masked quantity = %q, want %q", got, MaskedText)
	}
}

func TestFormatDateAndDateTime(t *testing.T) {
	if got := FormatDate("2026-11-27T10:20:30Z"); got != "2026-11-27" {
		t.Fatalf("date = %q", got)
	}
	if got := FormatDateTime("2026-11-27T10:20:30Z"); got != "2026-11-27 10:20" {
		t.Fatalf("datetime = %q", got)
	}
	if got := FormatDate(maskedSentinel); got != MaskedText {
		t.Fatalf("masked date = %q", got)
	}
}
