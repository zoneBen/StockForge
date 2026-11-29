package inventory

import (
	"context"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// Service exposes inventory read queries.
type Service struct {
	store          *Store
	documentAccess DocumentAccess
}

// NewService builds the query service.
func NewService(store *Store) *Service { return &Service{store: store} }

// ListStock returns stock balances within the warehouse data scope.
func (s *Service) ListStock(ctx context.Context, tenantID int64, caps *authx.Capabilities, f StockFilter, page httpx.Pagination) ([]StockDTO, int64, error) {
	ids, restricted := scope.WarehouseIDs(caps, ScopeStock)
	out, total, err := s.store.ListStock(ctx, tenantID, ids, restricted, f, page)
	if err != nil {
		return nil, 0, apperr.Internal("internal server error").WithCause(err)
	}
	return out, total, nil
}

// ListLedger returns ledger rows within the warehouse data scope.
func (s *Service) ListLedger(ctx context.Context, tenantID int64, caps *authx.Capabilities, f LedgerFilter, page httpx.Pagination) ([]LedgerDTO, int64, error) {
	ids, restricted := scope.WarehouseIDs(caps, ScopeLedger)
	out, total, err := s.store.ListLedger(ctx, tenantID, ids, restricted, f, page)
	if err != nil {
		return nil, 0, apperr.Internal("internal server error").WithCause(err)
	}
	return out, total, nil
}
