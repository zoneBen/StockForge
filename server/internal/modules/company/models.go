// Package company manages the tenant company profile used by print templates.
// It uses handwritten parameterized SQL.
package company

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"stockforge/server/internal/core/apperr"
)

// Field length limits enforced by the API and the database schema.
const (
	MaxName        = 128
	MaxShortName   = 64
	MaxAddress     = 255
	MaxPhone       = 32
	MaxEmail       = 128
	MaxTaxNo       = 64
	MaxBankName    = 128
	MaxBankAccount = 64
	MaxWebsite     = 128
)

// CompanyProfileDTO is the tenant company information exposed by the API.
type CompanyProfileDTO struct {
	Name            string  `json:"name"`
	ShortName       *string `json:"short_name"`
	LogoFileID      *string `json:"logo_file_id"`
	SealFileID      *string `json:"seal_file_id"`
	SignatureFileID *string `json:"signature_file_id"`
	Address         *string `json:"address"`
	Phone           *string `json:"phone"`
	Email           *string `json:"email"`
	TaxNo           *string `json:"tax_no"`
	BankName        *string `json:"bank_name"`
	BankAccount     *string `json:"bank_account"`
	Website         *string `json:"website"`
	UpdatedAt       *string `json:"updated_at"`
}

// CompanyProfileInput is the editable subset accepted by PUT /api/v1/company.
type CompanyProfileInput struct {
	Name        string
	ShortName   string
	LogoFileID  string
	SealFileID  string
	Address     string
	Phone       string
	Email       string
	TaxNo       string
	BankName    string
	BankAccount string
	Website     string
}

// normalizeInput trims every editable field.
func normalizeInput(in CompanyProfileInput) CompanyProfileInput {
	in.Name = strings.TrimSpace(in.Name)
	in.ShortName = strings.TrimSpace(in.ShortName)
	in.LogoFileID = strings.TrimSpace(in.LogoFileID)
	in.SealFileID = strings.TrimSpace(in.SealFileID)
	in.Address = strings.TrimSpace(in.Address)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(in.Email)
	in.TaxNo = strings.TrimSpace(in.TaxNo)
	in.BankName = strings.TrimSpace(in.BankName)
	in.BankAccount = strings.TrimSpace(in.BankAccount)
	in.Website = strings.TrimSpace(in.Website)
	return in
}

// validateInput checks required fields and length limits.
/* ------------------------------------------------------------------ */
/* Named company image assets                                         */
/* ------------------------------------------------------------------ */

// Asset limits enforced by the API and the database schema.
const (
	MaxAssets     = 50
	MaxAssetCode  = 32
	MaxAssetName  = 64
	MaxAssetOrder = 10000
)

var assetCodeRE = regexp.MustCompile(`^[a-z0-9_]+$`)

// CompanyAssetDTO is one named image available to print templates.
type CompanyAssetDTO struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	FileID    string `json:"file_id"`
	SortOrder int    `json:"sort_order"`
	CreatedAt string `json:"created_at"`
}

// CompanyAssetInput creates an asset.
type CompanyAssetInput struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	FileID    string `json:"file_id"`
	SortOrder int    `json:"sort_order,omitempty"`
}

// CompanyAssetUpdate updates the mutable asset fields. FileID empty keeps the
// current image; SortOrder nil keeps the current order.
type CompanyAssetUpdate struct {
	Name      string `json:"name"`
	FileID    string `json:"file_id,omitempty"`
	SortOrder *int   `json:"sort_order,omitempty"`
}

// normalizeAssetCode trims and lowercases a code. Callers validate the result
// with validateAssetCode before persisting it.
func normalizeAssetCode(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func validateAssetCode(code string) error {
	if code == "" || len(code) > MaxAssetCode {
		return apperr.Validation("code is required and must be at most 32 characters")
	}
	if !assetCodeRE.MatchString(code) {
		return apperr.Validation("code may only contain lowercase letters, digits and underscore")
	}
	return nil
}

func normalizeAssetName(raw string) string {
	return strings.TrimSpace(raw)
}

func validateAssetName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return apperr.Validation("name is required")
	}
	if utf8.RuneCountInString(name) > MaxAssetName {
		return apperr.Validation("name is too long")
	}
	return nil
}

func validateAssetSortOrder(order int) error {
	if order < 0 || order > MaxAssetOrder {
		return apperr.Validation("sort_order must be between 0 and 10000")
	}
	return nil
}

func validateInput(in CompanyProfileInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.Validation("name is required")
	}
	checks := []struct {
		field string
		value string
		max   int
	}{
		{"name", in.Name, MaxName},
		{"short_name", in.ShortName, MaxShortName},
		{"address", in.Address, MaxAddress},
		{"phone", in.Phone, MaxPhone},
		{"email", in.Email, MaxEmail},
		{"tax_no", in.TaxNo, MaxTaxNo},
		{"bank_name", in.BankName, MaxBankName},
		{"bank_account", in.BankAccount, MaxBankAccount},
		{"website", in.Website, MaxWebsite},
	}
	for _, check := range checks {
		if utf8.RuneCountInString(check.value) > check.max {
			return apperr.Validation(check.field + " is too long")
		}
	}
	return nil
}
