package company

import (
	"context"
	"errors"
	"strconv"
	"strings"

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
	if in.LogoFileID != "" {
		fileID, parseErr := strconv.ParseInt(in.LogoFileID, 10, 64)
		if parseErr != nil || fileID <= 0 {
			return nil, apperr.Validation("logo_file_id is invalid")
		}
		exists, checkErr := s.store.FileExists(ctx, actor.TenantID, fileID)
		if checkErr != nil {
			return nil, apperr.Internal("internal server error").WithCause(checkErr)
		}
		if !exists {
			return nil, apperr.Validation("logo_file_id does not exist")
		}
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

/* ------------------------------------------------------------------ */
/* Named company image assets                                         */
/* ------------------------------------------------------------------ */

// ListAssets returns the tenant's live named images.
func (s *Service) ListAssets(ctx context.Context, tenantID int64) ([]CompanyAssetDTO, error) {
	list, err := s.store.ListAssets(ctx, tenantID)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	out := make([]CompanyAssetDTO, 0, len(list))
	for _, a := range list {
		out = append(out, toAssetDTO(a))
	}
	return out, nil
}

// CreateAsset validates and stores a named image.
func (s *Service) CreateAsset(ctx context.Context, actor audit.Actor, in CompanyAssetInput) (*CompanyAssetDTO, error) {
	code := normalizeAssetCode(in.Code)
	if err := validateAssetCode(code); err != nil {
		return nil, err
	}
	name := normalizeAssetName(in.Name)
	if err := validateAssetName(name); err != nil {
		return nil, err
	}
	if err := validateAssetSortOrder(in.SortOrder); err != nil {
		return nil, err
	}
	fileID, err := parseAssetFileID(in.FileID)
	if err != nil {
		return nil, err
	}
	exists, err := s.store.FileExists(ctx, actor.TenantID, fileID)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	if !exists {
		return nil, apperr.Validation("file_id does not exist")
	}
	count, err := s.store.CountAssets(ctx, actor.TenantID)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	if count >= MaxAssets {
		return nil, apperr.Conflict("at most " + strconv.Itoa(MaxAssets) + " company assets are allowed")
	}
	used, err := s.store.AssetCodeExists(ctx, actor.TenantID, code)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	if used {
		return nil, apperr.Conflict("company asset code already exists")
	}
	asset := &CompanyAsset{
		TenantID:  actor.TenantID,
		Code:      code,
		Name:      name,
		FileID:    fileID,
		SortOrder: in.SortOrder,
	}
	if err := s.store.InsertAsset(ctx, actor, asset); err != nil {
		return nil, mapAssetError(err)
	}
	out := toAssetDTO(*asset)
	return &out, nil
}

// UpdateAsset changes the display name, image and/or ordering. The code is
// immutable so existing templates keep resolving to the same image.
func (s *Service) UpdateAsset(ctx context.Context, actor audit.Actor, id int64, in CompanyAssetUpdate) (*CompanyAssetDTO, error) {
	before, err := s.store.GetAsset(ctx, actor.TenantID, id)
	if err != nil {
		return nil, mapAssetError(err)
	}
	name := normalizeAssetName(in.Name)
	if err := validateAssetName(name); err != nil {
		return nil, err
	}
	after := *before
	after.Name = name
	if strings.TrimSpace(in.FileID) != "" {
		fileID, err := parseAssetFileID(in.FileID)
		if err != nil {
			return nil, err
		}
		exists, err := s.store.FileExists(ctx, actor.TenantID, fileID)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		if !exists {
			return nil, apperr.Validation("file_id does not exist")
		}
		after.FileID = fileID
	}
	if in.SortOrder != nil {
		if err := validateAssetSortOrder(*in.SortOrder); err != nil {
			return nil, err
		}
		after.SortOrder = *in.SortOrder
	}
	if err := s.store.UpdateAsset(ctx, actor, *before, after); err != nil {
		return nil, mapAssetError(err)
	}
	out := toAssetDTO(after)
	return &out, nil
}

// DeleteAsset soft-deletes a named image.
func (s *Service) DeleteAsset(ctx context.Context, actor audit.Actor, id int64) error {
	if err := s.store.DeleteAsset(ctx, actor, actor.TenantID, id); err != nil {
		return mapAssetError(err)
	}
	return nil
}

func parseAssetFileID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("file_id must be a positive integer string")
	}
	return id, nil
}

func mapAssetError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrAssetNotFound):
		return apperr.NotFound("company asset not found")
	case errors.Is(err, ErrAssetDuplicate):
		return apperr.Conflict("company asset code already exists")
	default:
		return apperr.Internal("internal server error").WithCause(err)
	}
}
