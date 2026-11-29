package masterdata

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// ListPartnerPrices returns tiers within the caller's partner data scope.
func (s *Service) ListPartnerPrices(ctx context.Context, tenantID int64, caps *authx.Capabilities, f PartnerPriceFilter, page httpx.Pagination) ([]PartnerPriceDTO, int64, error) {
	ids, restricted := scope.PartnerIDs(caps, ScopePartner)
	out, total, err := s.store.ListPartnerPrices(ctx, tenantID, ids, restricted, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	return out, total, nil
}

// GetPartnerPrice loads one tier inside the caller's partner scope.
func (s *Service) GetPartnerPrice(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*PartnerPriceDTO, error) {
	out, err := s.store.GetPartnerPrice(ctx, tenantID, id)
	if errors.Is(err, ErrNotFound) {
		return nil, apperr.NotFound("partner price not found")
	}
	if err != nil {
		return nil, internal(err)
	}
	partnerID, _ := parseID(out.PartnerID)
	ids, restricted := scope.PartnerIDs(caps, ScopePartner)
	if !scope.Contains(ids, restricted, partnerID) {
		return nil, apperr.NotFound("partner price not found")
	}
	return out, nil
}

// CreatePartnerPrice creates a tier.
func (s *Service) CreatePartnerPrice(ctx context.Context, actor audit.Actor, in PartnerPriceInput) (*PartnerPriceDTO, error) {
	partnerID, productID, skuID, minQty, price, from, to, _, err := s.parsePartnerPrice(in)
	if err != nil {
		return nil, err
	}
	if err := s.validatePriceRefs(ctx, actor.TenantID, partnerID, productID); err != nil {
		return nil, err
	}
	out, err := s.store.CreatePartnerPrice(ctx, actor, in, partnerID, productID, skuID, minQty, price, from, to)
	if err != nil {
		return nil, mapStoreError(err, "a price for this partner/product/tier already exists", "partner price not found")
	}
	return out, nil
}

// UpdatePartnerPrice edits a tier.
func (s *Service) UpdatePartnerPrice(ctx context.Context, actor audit.Actor, id int64, in PartnerPriceInput) (*PartnerPriceDTO, error) {
	partnerID, productID, skuID, minQty, price, from, to, _, err := s.parsePartnerPrice(in)
	if err != nil {
		return nil, err
	}
	if err := s.validatePriceRefs(ctx, actor.TenantID, partnerID, productID); err != nil {
		return nil, err
	}
	out, err := s.store.UpdatePartnerPrice(ctx, actor, id, in, partnerID, productID, skuID, minQty, price, from, to)
	if err != nil {
		return nil, mapStoreError(err, "a price for this partner/product/tier already exists", "partner price not found")
	}
	return out, nil
}

// DeletePartnerPrice soft-deletes a tier.
func (s *Service) DeletePartnerPrice(ctx context.Context, actor audit.Actor, id int64) error {
	if err := s.store.DeletePartnerPrice(ctx, actor, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("partner price not found")
		}
		return internal(err)
	}
	return nil
}

// ResolvePartnerPrice returns the best tier for a partner/product/quantity.
func (s *Service) ResolvePartnerPrice(ctx context.Context, tenantID int64, caps *authx.Capabilities, partnerID, productID, skuID int64, quantity decimal.Decimal, date time.Time) (*PriceResolution, error) {
	if partnerID <= 0 || productID <= 0 {
		return nil, apperr.Validation("partner_id and product_id are required")
	}
	if !quantity.IsPositive() {
		return nil, apperr.Validation("quantity must be > 0")
	}
	ids, restricted := scope.PartnerIDs(caps, ScopePartner)
	if !scope.Contains(ids, restricted, partnerID) {
		return nil, apperr.NotFound("partner not found in data scope")
	}
	// When the caller omits the SKU, fall back to the product's default SKU so
	// prices stored against that SKU still resolve. Product-wide rows (sku_id=0)
	// keep matching as a wildcard.
	if skuID <= 0 {
		if product, err := s.store.GetProduct(ctx, tenantID, productID); err == nil {
			if id, parseErr := parseID(product.DefaultSKUID); parseErr == nil {
				skuID = id
			}
		}
	}
	item, err := s.store.ResolvePartnerPrice(ctx, tenantID, partnerID, productID, skuID, quantity, date)
	if errors.Is(err, ErrNotFound) {
		return &PriceResolution{Found: false, Source: "NONE"}, nil
	}
	if err != nil {
		return nil, internal(err)
	}
	out := &PriceResolution{Found: true, ID: &item.ID, Price: &item.Price, MinQty: &item.MinQty, Source: "PARTNER"}
	out.ValidFrom, out.ValidTo = item.ValidFrom, item.ValidTo
	return out, nil
}

func (s *Service) validatePriceRefs(ctx context.Context, tenantID, partnerID, productID int64) error {
	if _, err := s.store.GetPartner(ctx, tenantID, partnerID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.Validation("partner not found")
		}
		return internal(err)
	}
	if _, err := s.store.GetProduct(ctx, tenantID, productID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.Validation("product not found")
		}
		return internal(err)
	}
	return nil
}

func (s *Service) parsePartnerPrice(in PartnerPriceInput) (partnerID, productID, skuID int64, minQty, price decimal.Decimal, from, to *time.Time, enabled bool, err error) {
	partnerID, err = parseID(in.PartnerID)
	if err != nil {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation("partner_id is invalid")
	}
	productID, err = parseID(in.ProductID)
	if err != nil {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation("product_id is invalid")
	}
	if strings.TrimSpace(in.SKUID) != "" {
		skuID, err = parseID(in.SKUID)
		if err != nil {
			return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation("sku_id is invalid")
		}
	}
	minQty, err = dec.ParseOrZero(in.MinQty)
	if err != nil {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation("min_qty is invalid")
	}
	if err := dec.NonNegative(minQty, "min_qty"); err != nil {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation(err.Error())
	}
	price, err = dec.Parse(in.Price)
	if err != nil {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation("price is invalid")
	}
	if err := dec.NonNegative(price, "price"); err != nil {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation(err.Error())
	}
	if from, err = parseOptionalDate(in.ValidFrom); err != nil {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation("valid_from must be YYYY-MM-DD")
	}
	if to, err = parseOptionalDate(in.ValidTo); err != nil {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation("valid_to must be YYYY-MM-DD")
	}
	if from != nil && to != nil && to.Before(*from) {
		return 0, 0, 0, decimal.Zero, decimal.Zero, nil, nil, false, apperr.Validation("valid_to must not be before valid_from")
	}
	enabled = true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return partnerID, productID, skuID, minQty, price, from, to, enabled, nil
}

func parseOptionalDate(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
