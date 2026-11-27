// Package masterdata implements units, categories, warehouses, partners and
// products/SKUs (docs/03 §4). It uses handwritten parameterized SQL.
package masterdata

import "github.com/shopspring/decimal"

// Data-scope resources used by this module.
const (
	ScopeWarehouse = "masterdata.warehouse"
	ScopePartner   = "masterdata.partner"
)

// Field-policy resource for products.
const PolicyProduct = "masterdata.product"

// Product types accepted by the API.
const (
	ProductRaw      = "RAW"
	ProductSemi     = "SEMI"
	ProductFinished = "FINISHED"
	ProductService  = "SERVICE"
)

// Partner types accepted by the API.
const (
	PartnerCustomer = "CUSTOMER"
	PartnerSupplier = "SUPPLIER"
	PartnerBoth     = "BOTH"
)

// UnitDTO is one unit of measure.
type UnitDTO struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Decimals int    `json:"decimals"`
}

// CategoryDTO is one product category.
type CategoryDTO struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Name     string  `json:"name"`
	SortNo   int     `json:"sort_no"`
}

// WarehouseDTO is one warehouse.
type WarehouseDTO struct {
	ID        string  `json:"id"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Address   *string `json:"address"`
	IsDefault bool    `json:"is_default"`
	Enabled   bool    `json:"enabled"`
}

// PartnerDTO is one customer/supplier.
type PartnerDTO struct {
	ID           string  `json:"id"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	PartnerType  string  `json:"partner_type"`
	Enabled      bool    `json:"enabled"`
	Contact      *string `json:"contact"`
	Phone        *string `json:"phone"`
	Address      *string `json:"address"`
	TaxNo        *string `json:"tax_no"`
	BankName     *string `json:"bank_name"`
	BankAccount  *string `json:"bank_account"`
	CreditLimit  string  `json:"credit_limit"`
	PaymentDays  int     `json:"payment_days"`
	CustomFields any     `json:"custom_fields,omitempty"`
}

// UnitConversionDTO is one product unit conversion.
type UnitConversionDTO struct {
	UnitID      string `json:"unit_id"`
	UnitName    string `json:"unit_name"`
	RatioToBase string `json:"ratio_to_base"`
}

// ProductDTO is the client-facing product with default-SKU pricing.
type ProductDTO struct {
	ID              string              `json:"id"`
	Code            string              `json:"code"`
	Name            string              `json:"name"`
	CategoryID      *string             `json:"category_id"`
	CategoryName    *string             `json:"category_name"`
	ProductType     string              `json:"product_type"`
	BaseUnitID      string              `json:"base_unit_id"`
	BaseUnitName    string              `json:"base_unit_name"`
	Brand           *string             `json:"brand"`
	Model           *string             `json:"model"`
	Spec            *string             `json:"spec"`
	BarcodeDefault  *string             `json:"barcode_default"`
	TrackBatch      bool                `json:"track_batch"`
	TrackSerial     bool                `json:"track_serial"`
	ShelfLifeDays   *int                `json:"shelf_life_days"`
	LowSafeStock    string              `json:"low_safe_stock"`
	HighSafeStock   *string             `json:"high_safe_stock"`
	Enabled         bool                `json:"enabled"`
	CustomFields    any                 `json:"custom_fields,omitempty"`
	DefaultSKUID    string              `json:"default_sku_id"`
	PurchasePrice   string              `json:"purchase_price"`
	RetailPrice     string              `json:"retail_price"`
	WholesalePrice  string              `json:"wholesale_price"`
	MinPrice        string              `json:"min_price"`
	UnitConversions []UnitConversionDTO `json:"unit_conversions"`
}

// UnitConversionInput is one conversion supplied on product create/update.
type UnitConversionInput struct {
	UnitID      int64
	RatioToBase decimal.Decimal
}

// ProductInput is the use-case input for product create/update.
type ProductInput struct {
	Code            string
	Name            string
	CategoryID      int64
	ProductType     string
	BaseUnitID      int64
	Brand           string
	Model           string
	Spec            string
	BarcodeDefault  string
	TrackBatch      bool
	TrackSerial     bool
	ShelfLifeDays   *int
	LowSafeStock    decimal.Decimal
	HighSafeStock   *decimal.Decimal
	Enabled         *bool
	CustomFields    any
	PurchasePrice   decimal.Decimal
	RetailPrice     decimal.Decimal
	WholesalePrice  decimal.Decimal
	MinPrice        decimal.Decimal
	UnitConversions []UnitConversionInput
}

// WarehouseInput is the use-case input for warehouse create/update.
type WarehouseInput struct {
	Code      string
	Name      string
	Address   string
	IsDefault *bool
	Enabled   *bool
}

// PartnerInput is the use-case input for partner create/update.
type PartnerInput struct {
	Code         string
	Name         string
	PartnerType  string
	Enabled      *bool
	Contact      string
	Phone        string
	Address      string
	TaxNo        string
	BankName     string
	BankAccount  string
	CreditLimit  decimal.Decimal
	PaymentDays  int
	CustomFields any
}

// ProductListFilter holds validated list query options.
type ProductListFilter struct {
	Q          string
	CategoryID int64
	Enabled    *bool
}

// ProductSearchFilter holds validated search options.
type ProductSearchFilter struct {
	Q       string
	Barcode string
}

// PartnerListFilter holds validated list query options.
type PartnerListFilter struct {
	PartnerType string
	Q           string
	Enabled     *bool
}

// ValidProductType reports whether t is an accepted product type.
func ValidProductType(t string) bool {
	switch t {
	case ProductRaw, ProductSemi, ProductFinished, ProductService:
		return true
	default:
		return false
	}
}

// ValidPartnerType reports whether t is an accepted partner type.
func ValidPartnerType(t string) bool {
	switch t {
	case PartnerCustomer, PartnerSupplier, PartnerBoth:
		return true
	default:
		return false
	}
}
