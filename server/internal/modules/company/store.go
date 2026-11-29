package company

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
)

const profileColumns = `
	name, short_name, logo_file_id, seal_file_id, signature_file_id,
	address, phone, email, tax_no, bank_name, bank_account, website, updated_at`

// Store is the company-profile repository.
type Store struct {
	db    *sql.DB
	ids   *idgen.Generator
	now   clock.Clock
	audit *audit.Writer
}

// NewStore builds a store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now, audit: audit.New(ids, now)}
}

// Get loads the tenant profile. A missing row yields an empty profile so a
// tenant created before the seed can still fill the form.
func (s *Store) Get(ctx context.Context, tenantID int64) (*CompanyProfileDTO, error) {
	dto, err := scanProfile(s.db.QueryRowContext(ctx, `
		SELECT`+profileColumns+`
		FROM sys_company_profile
		WHERE tenant_id = ?`, tenantID))
	if errors.Is(err, sql.ErrNoRows) {
		return &CompanyProfileDTO{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load company profile: %w", err)
	}
	return dto, nil
}

// Update upserts the tenant profile and appends an audit row in the same
// transaction.
func (s *Store) Update(ctx context.Context, actor audit.Actor, before *CompanyProfileDTO, in CompanyProfileInput) (*CompanyProfileDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update company profile: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_company_profile
		    (tenant_id, name, short_name, seal_file_id, address, phone, email, tax_no,
		     bank_name, bank_account, website)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
		    name = VALUES(name),
		    short_name = VALUES(short_name),
		    seal_file_id = VALUES(seal_file_id),
		    address = VALUES(address),
		    phone = VALUES(phone),
		    email = VALUES(email),
		    tax_no = VALUES(tax_no),
		    bank_name = VALUES(bank_name),
		    bank_account = VALUES(bank_account),
		    website = VALUES(website),
		    updated_at = CURRENT_TIMESTAMP(3)`,
		actor.TenantID, in.Name, nullString(in.ShortName), nullString(in.SealFileID),
		nullString(in.Address), nullString(in.Phone), nullString(in.Email), nullString(in.TaxNo),
		nullString(in.BankName), nullString(in.BankAccount), nullString(in.Website),
	); err != nil {
		return nil, fmt.Errorf("upsert company profile: %w", err)
	}

	dto, err := scanProfile(tx.QueryRowContext(ctx, `
		SELECT`+profileColumns+`
		FROM sys_company_profile
		WHERE tenant_id = ?`, actor.TenantID))
	if err != nil {
		return nil, fmt.Errorf("reload company profile: %w", err)
	}

	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action:     audit.ActionUpdate,
		EntityType: "sys_company_profile",
		EntityID:   actor.TenantID,
		Before:     before,
		After:      dto,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update company profile: %w", err)
	}
	return dto, nil
}

// SealFileExists reports whether fileID is a live file of the tenant.
func (s *Store) SealFileExists(ctx context.Context, tenantID, fileID int64) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_file
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, fileID).Scan(&count); err != nil {
		return false, fmt.Errorf("check seal file: %w", err)
	}
	return count > 0, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProfile(row rowScanner) (*CompanyProfileDTO, error) {
	var (
		dto         CompanyProfileDTO
		shortName   sql.NullString
		logoID      sql.NullInt64
		sealID      sql.NullInt64
		signatureID sql.NullInt64
		address     sql.NullString
		phone       sql.NullString
		email       sql.NullString
		taxNo       sql.NullString
		bankName    sql.NullString
		bankAccount sql.NullString
		website     sql.NullString
		updatedAt   sql.NullTime
	)
	if err := row.Scan(
		&dto.Name, &shortName, &logoID, &sealID, &signatureID,
		&address, &phone, &email, &taxNo, &bankName, &bankAccount, &website,
		&updatedAt,
	); err != nil {
		return nil, err
	}
	dto.ShortName = nullStringPtr(shortName)
	dto.LogoFileID = nullIDPtr(logoID)
	dto.SealFileID = nullIDPtr(sealID)
	dto.SignatureFileID = nullIDPtr(signatureID)
	dto.Address = nullStringPtr(address)
	dto.Phone = nullStringPtr(phone)
	dto.Email = nullStringPtr(email)
	dto.TaxNo = nullStringPtr(taxNo)
	dto.BankName = nullStringPtr(bankName)
	dto.BankAccount = nullStringPtr(bankAccount)
	dto.Website = nullStringPtr(website)
	if updatedAt.Valid {
		formatted := updatedAt.Time.Format(time.RFC3339)
		dto.UpdatedAt = &formatted
	}
	return &dto, nil
}

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func nullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func nullIDPtr(v sql.NullInt64) *string {
	if !v.Valid {
		return nil
	}
	s := strconv.FormatInt(v.Int64, 10)
	return &s
}
