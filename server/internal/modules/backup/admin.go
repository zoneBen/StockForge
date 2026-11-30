package backup

import (
	"context"
	"fmt"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/maintenance"
)

// Policies loads the tenant policies, seeding defaults when the rows are
// missing. Without a store it returns the config-derived defaults so the API
// still documents its shape.
func (s *Service) Policies(ctx context.Context, tenantID int64) ([]PolicyDTO, error) {
	if s.store == nil {
		out := make([]PolicyDTO, 0, 2)
		for _, p := range s.DefaultPolicies() {
			out = append(out, policyDTO(p))
		}
		return out, nil
	}
	if err := s.store.SeedPolicies(ctx, s.DefaultPolicies()); err != nil {
		return nil, fmt.Errorf("seed backup policies: %w", err)
	}
	policies, err := s.store.ListPolicies(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if len(policies) == 0 {
		// A tenant created after seeding still gets the defaults on first read.
		for _, p := range s.DefaultPolicies() {
			p.TenantID = tenantID
			if err := s.store.UpdatePolicy(ctx, p); err != nil {
				return nil, err
			}
		}
		policies, err = s.store.ListPolicies(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	}
	out := make([]PolicyDTO, 0, len(policies))
	for _, p := range policies {
		out = append(out, policyDTO(p))
	}
	return out, nil
}

// UpdatePolicies applies partial changes for DB and FILES and returns the
// resulting policies.
func (s *Service) UpdatePolicies(ctx context.Context, actor audit.Actor, tenantID int64, updates []PolicyUpdate) ([]PolicyDTO, error) {
	if s.store == nil {
		return nil, ErrNotConfigured
	}
	if err := s.store.SeedPolicies(ctx, s.DefaultPolicies()); err != nil {
		return nil, err
	}
	current, err := s.store.ListPolicies(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	byKind := make(map[Kind]Policy, len(current))
	for _, p := range current {
		byKind[p.Kind] = p
	}
	for _, update := range updates {
		existing, ok := byKind[update.Kind]
		if !ok {
			existing = Policy{TenantID: tenantID, Kind: update.Kind}
			for _, def := range s.DefaultPolicies() {
				if def.Kind == update.Kind {
					existing = def
					existing.TenantID = tenantID
				}
			}
		}
		next := applyPolicyUpdate(existing, update)
		if err := ValidatePolicy(next); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrPolicyInvalid, err)
		}
		if err := s.store.UpdatePolicy(ctx, next); err != nil {
			return nil, err
		}
		byKind[next.Kind] = next
		if s.audit != nil && s.db != nil {
			_ = s.audit.Write(ctx, s.db, actor, audit.Entry{
				Action:     audit.ActionUpdate,
				EntityType: "sys_backup_policy",
				EntityID:   tenantID,
				After:      policyDTO(next),
			})
		}
	}
	return s.Policies(ctx, tenantID)
}

func applyPolicyUpdate(p Policy, update PolicyUpdate) Policy {
	if update.Enabled != nil {
		p.Enabled = *update.Enabled
	}
	if update.Schedule != nil {
		p.Schedule = *update.Schedule
	}
	if update.IntervalHours != nil {
		p.IntervalHours = *update.IntervalHours
	}
	if update.AtTime != nil {
		p.AtTime = *update.AtTime
	}
	if update.Weekday != nil {
		p.Weekday = *update.Weekday
	}
	if update.RetentionDays != nil {
		p.RetentionDays = *update.RetentionDays
	}
	return p
}

// RecentRuns returns the latest run rows for the tenant.
func (s *Service) RecentRuns(ctx context.Context, tenantID int64, limit int) ([]RunDTO, error) {
	if s.store == nil {
		return []RunDTO{}, nil
	}
	runs, err := s.store.RecentRuns(ctx, tenantID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]RunDTO, 0, len(runs))
	for _, run := range runs {
		out = append(out, runDTO(run))
	}
	return out, nil
}

// Status reports maintenance mode and whether a backup/restore is active.
func (s *Service) Status() Status {
	return Status{Maintenance: maintenance.Active(), Running: s.running()}
}

func (s *Service) running() bool {
	for _, kind := range []Kind{KindDB, KindFiles} {
		mu := s.kindLock(kind)
		if mu.TryLock() {
			mu.Unlock()
			continue
		}
		return true
	}
	return false
}

// ListArchives returns catalogue rows of the given kind, newest first.
func (s *Service) ListArchives(ctx context.Context, tenantID int64, kind Kind) ([]ArchiveDTO, error) {
	if s.store == nil {
		list, err := s.List()
		if err != nil {
			return nil, err
		}
		out := make([]ArchiveDTO, 0, len(list))
		for _, info := range list {
			if kind != "" && Kind(info.Kind) != kind {
				continue
			}
			out = append(out, ArchiveDTO{
				Name: info.Name, Kind: info.Kind, SizeBytes: info.SizeBytes,
				CreatedAt: info.CreatedAt, Status: "COMPLETE",
			})
		}
		return out, nil
	}
	kinds := []Kind{kind}
	if kind == "" {
		kinds = []Kind{KindDB, KindFiles}
	}
	var out []ArchiveDTO
	for _, k := range kinds {
		archives, err := s.store.ListArchives(ctx, tenantID, k)
		if err != nil {
			return nil, err
		}
		for _, a := range archives {
			out = append(out, archiveDTO(a))
		}
	}
	return out, nil
}
