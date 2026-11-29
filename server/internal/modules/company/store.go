package company

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
)

// auditActionDelete is the audit verb for soft-deleted rows.
const auditActionDelete = "DELETE"

const profileColumns = `
	name, short_name, logo_file_id, seal_file_id, signature_file_id,
	address, phone, email, tax_no, bank_name, bank_account, website, updated_at`

// Asset store errors. They are mapped to API errors by the service.
var (
	ErrAssetNotFound  = errors.New("company: asset not found")
	ErrAssetDuplicate = errors.New("company: asset code already exists")
)

// CompanyAsset is one sys_company_asset row.
type CompanyAsset struct {
	ID        int64
	TenantID  int64
	Code      string
	Name      string
	FileID    int64
	SortOrder int
	CreatedAt time.Time
}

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
		    (tenant_id, name, short_name, logo_file_id, seal_file_id, address, phone, email, tax_no,
		     bank_name, bank_account, website)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
		    name = VALUES(name),
		    short_name = VALUES(short_name),
		    logo_file_id = VALUES(logo_file_id),
		    seal_file_id = VALUES(seal_file_id),
		    address = VALUES(address),
		    phone = VALUES(phone),
		    email = VALUES(email),
		    tax_no = VALUES(tax_no),
		    bank_name = VALUES(bank_name),
		    bank_account = VALUES(bank_account),
		    website = VALUES(website),
		    updated_at = CURRENT_TIMESTAMP(3)`,
		actor.TenantID, in.Name, nullString(in.ShortName), nullString(in.LogoFileID), nullString(in.SealFileID),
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
	return s.FileExists(ctx, tenantID, fileID)
}

// FileExists reports whether fileID is a live file of the tenant. Company
// assets share the same sys_file store as seals and product media.
func (s *Store) FileExists(ctx context.Context, tenantID, fileID int64) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_file
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, fileID).Scan(&count); err != nil {
		return false, fmt.Errorf("check file: %w", err)
	}
	return count > 0, nil
}

// CountAssets returns the number of live assets for a tenant.
func (s *Store) CountAssets(ctx context.Context, tenantID int64) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_company_asset
		WHERE tenant_id = ? AND deleted_at IS NULL`, tenantID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count company assets: %w", err)
	}
	return count, nil
}

// AssetCodeExists reports whether the code is already used, including
// soft-deleted rows (the unique key deliberately spans deleted rows).
func (s *Store) AssetCodeExists(ctx context.Context, tenantID int64, code string) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_company_asset
		WHERE tenant_id = ? AND code = ?`, tenantID, code).Scan(&count); err != nil {
		return false, fmt.Errorf("check company asset code: %w", err)
	}
	return count > 0, nil
}

// ListAssets returns live assets ordered for display.
func (s *Store) ListAssets(ctx context.Context, tenantID int64) ([]CompanyAsset, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, code, name, file_id, sort_order, created_at
		FROM sys_company_asset
		WHERE tenant_id = ? AND deleted_at IS NULL
		ORDER BY sort_order, code, id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list company assets: %w", err)
	}
	defer rows.Close()
	var out []CompanyAsset
	for rows.Next() {
		var a CompanyAsset
		if err := rows.Scan(&a.ID, &a.TenantID, &a.Code, &a.Name, &a.FileID,
			&a.SortOrder, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan company asset: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAsset loads one live asset.
func (s *Store) GetAsset(ctx context.Context, tenantID, id int64) (*CompanyAsset, error) {
	var a CompanyAsset
	err := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, code, name, file_id, sort_order, created_at
		FROM sys_company_asset
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id).
		Scan(&a.ID, &a.TenantID, &a.Code, &a.Name, &a.FileID, &a.SortOrder, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAssetNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get company asset: %w", err)
	}
	return &a, nil
}

// InsertAsset creates an asset and appends an audit row.
func (s *Store) InsertAsset(ctx context.Context, actor audit.Actor, a *CompanyAsset) error {
	a.ID = s.ids.Next()
	a.CreatedAt = s.now.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin company asset insert: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_company_asset
		    (id, tenant_id, code, name, file_id, sort_order, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.TenantID, a.Code, a.Name, a.FileID, a.SortOrder, a.CreatedAt); err != nil {
		if isDuplicate(err) {
			return ErrAssetDuplicate
		}
		return fmt.Errorf("insert company asset: %w", err)
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "sys_company_asset", EntityID: a.ID,
		After: toAssetDTO(*a),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit company asset insert: %w", err)
	}
	return nil
}

// UpdateAsset updates the name/file/order and appends an audit row.
func (s *Store) UpdateAsset(ctx context.Context, actor audit.Actor, before, after CompanyAsset) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin company asset update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE sys_company_asset
		SET name = ?, file_id = ?, sort_order = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		after.Name, after.FileID, after.SortOrder, after.TenantID, after.ID)
	if err != nil {
		return fmt.Errorf("update company asset: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAssetNotFound
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "sys_company_asset", EntityID: after.ID,
		Before: toAssetDTO(before), After: toAssetDTO(after),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit company asset update: %w", err)
	}
	return nil
}

// DeleteAsset soft-deletes an asset and appends an audit row.
func (s *Store) DeleteAsset(ctx context.Context, actor audit.Actor, tenantID, id int64) error {
	before, err := s.GetAsset(ctx, tenantID, id)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin company asset delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE sys_company_asset SET deleted_at = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		s.now.Now(), tenantID, id)
	if err != nil {
		return fmt.Errorf("delete company asset: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAssetNotFound
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: auditActionDelete, EntityType: "sys_company_asset", EntityID: id,
		Before: toAssetDTO(*before),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit company asset delete: %w", err)
	}
	return nil
}

func toAssetDTO(a CompanyAsset) CompanyAssetDTO {
	return CompanyAssetDTO{
		ID:        strconv.FormatInt(a.ID, 10),
		Code:      a.Code,
		Name:      a.Name,
		FileID:    strconv.FormatInt(a.FileID, 10),
		SortOrder: a.SortOrder,
		CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func isDuplicate(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "1062")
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
