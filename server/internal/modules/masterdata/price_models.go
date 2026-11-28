package masterdata

import "time"

// PolicyPartnerPrice is the field-policy resource for customer prices.
const PolicyPartnerPrice = "sales.partner_price"

// PartnerPrice is one customer-specific price tier.
type PartnerPrice struct {
	ID          int64
	TenantID    int64
	PartnerID   int64
	PartnerName string
	ProductID   int64
	ProductCode string
	ProductName string
	Spec        string
	SKUID       int64
	SKUBarcode  string
	MinQty      string
	Price       string
	ValidFrom   *time.Time
	ValidTo     *time.Time
	Enabled     bool
	UpdatedAt   time.Time
}

// PartnerPriceDTO is the list/editor payload.
type PartnerPriceDTO struct {
	ID          string  `json:"id"`
	PartnerID   string  `json:"partner_id"`
	PartnerName string  `json:"partner_name"`
	ProductID   string  `json:"product_id"`
	ProductCode string  `json:"product_code"`
	ProductName string  `json:"product_name"`
	Spec        *string `json:"spec"`
	SKUID       string  `json:"sku_id"`
	SKUBarcode  *string `json:"sku_barcode"`
	MinQty      string  `json:"min_qty"`
	Price       string  `json:"price"`
	ValidFrom   *string `json:"valid_from"`
	ValidTo     *string `json:"valid_to"`
	Enabled     bool    `json:"enabled"`
	UpdatedAt   string  `json:"updated_at"`
}

// PartnerPriceInput creates or updates a tier.
type PartnerPriceInput struct {
	PartnerID string
	ProductID string
	SKUID     string
	MinQty    string
	Price     string
	ValidFrom string
	ValidTo   string
	Enabled   *bool
}

// PartnerPriceFilter narrows the list.
type PartnerPriceFilter struct {
	PartnerID int64
	ProductID int64
	Q         string
}

// PriceResolution is the result of resolving a partner price for a line.
type PriceResolution struct {
	Found     bool    `json:"found"`
	ID        *string `json:"id"`
	Price     *string `json:"price"`
	MinQty    *string `json:"min_qty"`
	ValidFrom *string `json:"valid_from"`
	ValidTo   *string `json:"valid_to"`
	Source    string  `json:"source"`
}
