package company

import (
	"context"
	"errors"
	"strings"
	"testing"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
)

func TestValidateInput(t *testing.T) {
	base := CompanyProfileInput{Name: "测试公司"}

	t.Run("valid profile", func(t *testing.T) {
		if err := validateInput(base); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("name is required", func(t *testing.T) {
		assertValidation(t, validateInput(CompanyProfileInput{Name: "   "}))
	})

	limits := []struct {
		name  string
		build func() CompanyProfileInput
	}{
		{"name too long", func() CompanyProfileInput {
			in := base
			in.Name = strings.Repeat("名", MaxName+1)
			return in
		}},
		{"short_name too long", func() CompanyProfileInput {
			in := base
			in.ShortName = strings.Repeat("a", MaxShortName+1)
			return in
		}},
		{"address too long", func() CompanyProfileInput {
			in := base
			in.Address = strings.Repeat("a", MaxAddress+1)
			return in
		}},
		{"phone too long", func() CompanyProfileInput {
			in := base
			in.Phone = strings.Repeat("1", MaxPhone+1)
			return in
		}},
		{"email too long", func() CompanyProfileInput {
			in := base
			in.Email = strings.Repeat("a", MaxEmail+1)
			return in
		}},
		{"tax_no too long", func() CompanyProfileInput {
			in := base
			in.TaxNo = strings.Repeat("a", MaxTaxNo+1)
			return in
		}},
		{"bank_name too long", func() CompanyProfileInput {
			in := base
			in.BankName = strings.Repeat("a", MaxBankName+1)
			return in
		}},
		{"bank_account too long", func() CompanyProfileInput {
			in := base
			in.BankAccount = strings.Repeat("a", MaxBankAccount+1)
			return in
		}},
		{"website too long", func() CompanyProfileInput {
			in := base
			in.Website = strings.Repeat("a", MaxWebsite+1)
			return in
		}},
	}
	for _, tc := range limits {
		t.Run(tc.name, func(t *testing.T) {
			assertValidation(t, validateInput(tc.build()))
		})
	}

	t.Run("name limit counts runes not bytes", func(t *testing.T) {
		in := base
		in.Name = strings.Repeat("名", MaxName)
		if err := validateInput(in); err != nil {
			t.Fatalf("name at limit should pass: %v", err)
		}
	})
}

func TestNormalizeInputTrims(t *testing.T) {
	in := normalizeInput(CompanyProfileInput{
		Name:        "  公司  ",
		ShortName:   " 简称 ",
		LogoFileID:  " 99 ",
		SealFileID:  " 88 ",
		Address:     " 地址 ",
		Phone:       " 123 ",
		Email:       " a@b.c ",
		TaxNo:       " T ",
		BankName:    " 银行 ",
		BankAccount: " 6222 ",
		Website:     " https://example.com ",
	})
	if in.Name != "公司" || in.ShortName != "简称" || in.Address != "地址" ||
		in.Phone != "123" || in.Email != "a@b.c" || in.TaxNo != "T" ||
		in.BankName != "银行" || in.BankAccount != "6222" ||
		in.Website != "https://example.com" || in.LogoFileID != "99" || in.SealFileID != "88" {
		t.Fatalf("fields not trimmed: %+v", in)
	}
}

func TestUpdateRejectsInvalidLogoFileID(t *testing.T) {
	// The parse error is returned before the store is touched, so a nil store
	// keeps this a pure unit test.
	svc := NewService(nil)
	_, err := svc.Update(context.Background(), audit.Actor{TenantID: 1}, CompanyProfileInput{
		Name: "测试公司", LogoFileID: "not-a-number",
	})
	assertValidation(t, err)
	if err == nil || !strings.Contains(err.Error(), "logo_file_id is invalid") {
		t.Fatalf("error = %v, want logo_file_id is invalid", err)
	}
}

func assertValidation(t *testing.T, err error) {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("want apperr, got %v", err)
	}
	if appErr.Code != apperr.CodeValidation {
		t.Fatalf("code = %s, want %s", appErr.Code, apperr.CodeValidation)
	}
}
