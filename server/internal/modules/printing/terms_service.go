package printing

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
)

var termsCodeRE = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_.-]*$`)

// ListTerms returns the tenant's clause library.
func (s *Service) ListTerms(ctx context.Context, tenantID int64, includeDisabled bool) ([]TermsDTO, error) {
	list, err := s.store.ListTerms(ctx, tenantID, includeDisabled)
	if err != nil {
		return nil, internal(err)
	}
	out := make([]TermsDTO, 0, len(list))
	for _, item := range list {
		out = append(out, toTermsDTO(item))
	}
	return out, nil
}

// GetTerms returns one clause library entry.
func (s *Service) GetTerms(ctx context.Context, tenantID, id int64) (*TermsDTO, error) {
	item, err := s.store.GetTerms(ctx, tenantID, id)
	if err != nil {
		return nil, mapTermsError(err)
	}
	out := toTermsDTO(*item)
	return &out, nil
}

// CreateTerms validates and inserts a clause library entry.
func (s *Service) CreateTerms(ctx context.Context, actor audit.Actor, in TermsInput) (*TermsDTO, error) {
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	name := strings.TrimSpace(in.Name)
	content := strings.TrimSpace(in.Content)
	if err := validateTermsFields(code, name, content); err != nil {
		return nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	item := &Terms{
		TenantID: actor.TenantID, Code: code, Name: name,
		Content: content, Enabled: enabled,
	}
	if err := s.store.InsertTerms(ctx, actor, item); err != nil {
		return nil, mapTermsError(err)
	}
	out := toTermsDTO(*item)
	return &out, nil
}

// UpdateTerms applies the provided fields and writes an audit row.
func (s *Service) UpdateTerms(ctx context.Context, actor audit.Actor, id int64, in TermsUpdate) (*TermsDTO, error) {
	current, err := s.store.GetTerms(ctx, actor.TenantID, id)
	if err != nil {
		return nil, mapTermsError(err)
	}
	before := *current
	if raw := strings.TrimSpace(in.Code); raw != "" {
		current.Code = strings.ToUpper(raw)
	}
	if raw := strings.TrimSpace(in.Name); raw != "" {
		current.Name = raw
	}
	if raw := strings.TrimSpace(in.Content); raw != "" {
		current.Content = raw
	}
	if in.Enabled != nil {
		current.Enabled = *in.Enabled
	}
	if err := validateTermsFields(current.Code, current.Name, current.Content); err != nil {
		return nil, err
	}
	if err := s.store.UpdateTerms(ctx, actor, current, before); err != nil {
		return nil, mapTermsError(err)
	}
	out := toTermsDTO(*current)
	return &out, nil
}

// DeleteTerms soft-deletes a clause library entry.
func (s *Service) DeleteTerms(ctx context.Context, actor audit.Actor, tenantID, id int64) error {
	if err := s.store.DeleteTerms(ctx, actor, tenantID, id); err != nil {
		return mapTermsError(err)
	}
	return nil
}

func validateTermsFields(code, name, content string) error {
	if code == "" || len([]rune(code)) > maxTermsCodeLen {
		return apperr.Validation("code is required and must be <= 64 characters")
	}
	if !termsCodeRE.MatchString(code) {
		return apperr.Validation("code may only contain A-Z, 0-9, _, . and -")
	}
	if name == "" || len([]rune(name)) > maxTermsNameLen {
		return apperr.Validation("name is required and must be <= 128 characters")
	}
	if content == "" {
		return apperr.Validation("content is required")
	}
	if len([]rune(content)) > maxTermsContentLen {
		return apperr.Validation("content is longer than 20000 characters")
	}
	return nil
}

// resolveTermsID validates an optional template -> terms link for the tenant.
// An empty raw value clears the link.
func (s *Service) resolveTermsID(ctx context.Context, tenantID int64, raw string) (*int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := parseID(raw, "terms_id")
	if err != nil {
		return nil, err
	}
	if _, err := s.store.GetTerms(ctx, tenantID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Validation("terms_id does not exist")
		}
		return nil, internal(err)
	}
	return &id, nil
}

// loadTermsForTemplate returns the enabled terms linked to a template, or nil
// when the template has none (or the link was soft-deleted/disabled).
func (s *Service) loadTermsForTemplate(ctx context.Context, tenantID int64, t *Template) (*Terms, error) {
	if t == nil || t.TermsID == nil {
		return nil, nil
	}
	terms, err := s.store.GetTerms(ctx, tenantID, *t.TermsID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if !terms.Enabled {
		return nil, nil
	}
	return terms, nil
}

func mapTermsError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperr.NotFound("print terms not found")
	case errors.Is(err, ErrDuplicateCode):
		return apperr.Conflict("terms code already exists")
	default:
		return internal(err)
	}
}
