package company

import (
	"context"
	"strconv"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
)

// Service implements company-profile use cases.
type Service struct {
	store *Store
}

// NewService builds the service.
func NewService(store *Store) *Service { return &Service{store: store} }

// Get returns the tenant company profile.
func (s *Service) Get(ctx context.Context, tenantID int64) (*CompanyProfileDTO, error) {
	out, err := s.store.Get(ctx, tenantID)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	return out, nil
}

// Update validates and persists the editable company profile fields.
func (s *Service) Update(ctx context.Context, actor audit.Actor, in CompanyProfileInput) (*CompanyProfileDTO, error) {
	in = normalizeInput(in)
	if err := validateInput(in); err != nil {
		return nil, err
	}
	if in.SealFileID != "" {
		fileID, parseErr := strconv.ParseInt(in.SealFileID, 10, 64)
		if parseErr != nil || fileID <= 0 {
			return nil, apperr.Validation("seal_file_id is invalid")
		}
		exists, checkErr := s.store.SealFileExists(ctx, actor.TenantID, fileID)
		if checkErr != nil {
			return nil, apperr.Internal("internal server error").WithCause(checkErr)
		}
		if !exists {
			return nil, apperr.Validation("seal_file_id does not exist")
		}
	}
	before, err := s.store.Get(ctx, actor.TenantID)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	out, err := s.store.Update(ctx, actor, before, in)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	return out, nil
}
