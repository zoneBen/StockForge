package company

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizeAssetCode(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"  LOGO_01  ", "logo_01"},
		{"CompanySeal", "companyseal"},
		{"a1_b2", "a1_b2"},
	} {
		if got := normalizeAssetCode(tc.input); got != tc.want {
			t.Fatalf("normalizeAssetCode(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestValidateAssetCode(t *testing.T) {
	for _, code := range []string{"logo", "logo_01", "a"} {
		if err := validateAssetCode(code); err != nil {
			t.Fatalf("valid code %q rejected: %v", code, err)
		}
	}
	for _, code := range []string{"", "Logo", "logo-1", "logo 1", "中文", strings.Repeat("a", MaxAssetCode+1)} {
		if err := validateAssetCode(code); err == nil {
			t.Fatalf("invalid code %q accepted", code)
		}
	}
}

func TestValidateAssetInput(t *testing.T) {
	if err := validateAssetName("  "); err == nil {
		t.Fatal("empty asset name accepted")
	}
	if err := validateAssetName(strings.Repeat("名", MaxAssetName+1)); err == nil {
		t.Fatal("over-long asset name accepted")
	}
	if err := validateAssetName("公司 Logo"); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	for _, order := range []int{-1, MaxAssetOrder + 1} {
		if err := validateAssetSortOrder(order); err == nil {
			t.Fatalf("invalid sort_order %d accepted", order)
		}
	}
	if err := validateAssetSortOrder(0); err != nil {
		t.Fatalf("sort_order 0 rejected: %v", err)
	}
}

func TestParseAssetFileID(t *testing.T) {
	if id, err := parseAssetFileID(" 42 "); err != nil || id != 42 {
		t.Fatalf("parseAssetFileID = %d, %v; want 42", id, err)
	}
	for _, raw := range []string{"", "0", "-1", "abc"} {
		if _, err := parseAssetFileID(raw); err == nil {
			t.Fatalf("invalid file id %q accepted", raw)
		}
	}
}

func TestToAssetDTO(t *testing.T) {
	asset := CompanyAsset{
		ID: 7, Code: "logo", Name: "公司 Logo", FileID: 99, SortOrder: 10,
		CreatedAt: time.Date(2026, 11, 29, 10, 30, 0, 0, time.UTC),
	}
	dto := toAssetDTO(asset)
	if dto.ID != "7" || dto.FileID != "99" || dto.Code != "logo" ||
		dto.Name != "公司 Logo" || dto.SortOrder != 10 ||
		dto.CreatedAt != "2026-11-29T10:30:00Z" {
		t.Fatalf("unexpected DTO: %+v", dto)
	}
}
