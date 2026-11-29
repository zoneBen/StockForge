package printing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
)

// auditActionDelete is used for soft-deleted rows. The audit package exposes
// named constants for the other actions; deletes are rare enough here that a
// local constant keeps this module from widening the shared API.
const auditActionDelete = "DELETE"

// Store owns all printing SQL. Templates, bindings and the print log live in
// the doc_* tables created by migration 00006. Audit rows are written in the
// same transaction as the change (docs/03 §13.1).
type Store struct {
	db    *sql.DB
	ids   *idgen.Generator
	now   clock.Clock
	audit *audit.Writer
}

// NewStore builds the store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now, audit: audit.New(ids, now)}
}

// ErrNotFound is returned when a template or binding does not exist.
var ErrNotFound = errors.New("printing: not found")

// ErrDuplicateCode means another template already uses the code.
var ErrDuplicateCode = errors.New("printing: duplicate template code")

// Template is one doc_template row plus its current model.
type Template struct {
	ID             int64
	TenantID       int64
	Code           string
	Name           string
	DocType        string
	Engine         string
	Model          TemplateModel
	PageSize       string
	Orientation    string
	DefaultPrinter string
	Status         string
	CurrentVersion int
	IsDefault      bool
	TermsID        *int64
	TermsName      string
	CreatedBy      int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Binding is one doc_template_binding row (optionally joined with template
// display fields for list responses).
type Binding struct {
	ID           int64
	TenantID     int64
	TemplateID   int64
	TemplateCode string
	TemplateName string
	DocType      string
	PartnerID    *int64
	PartnerType  *string
	Priority     int
	IsDefault    bool
}

// PrintLog is one doc_print_log row with display joins.
type PrintLog struct {
	ID              int64
	TenantID        int64
	UserID          int64
	UserName        string
	TemplateID      int64
	TemplateName    string
	TemplateVersion int
	DocType         string
	DocID           int64
	DocNo           string
	Copies          int
	PageCount       *int
	Result          string
	ErrorMessage    string
	IP              string
	Device          string
	FileName        string
	FilePath        string
	TriggerSource   string
	SHA256          string
	SizeBytes       int64
	CreatedAt       time.Time
}

// CompanyProfile loads the tenant company profile. A missing row is not an
// error; templates simply render empty company variables.
func (s *Store) CompanyProfile(ctx context.Context, tenantID int64) (CompanyProfile, error) {
	var out CompanyProfile
	err := s.db.QueryRowContext(ctx, `
		SELECT name,
		       COALESCE(short_name, ''), COALESCE(address, ''), COALESCE(phone, ''),
		       COALESCE(email, ''), COALESCE(tax_no, ''), COALESCE(bank_name, ''),
		       COALESCE(bank_account, ''), COALESCE(website, ''), COALESCE(logo_file_id, 0),
		       COALESCE(seal_file_id, 0)
		FROM sys_company_profile
		WHERE tenant_id = ?`, tenantID).
		Scan(&out.Name, &out.ShortName, &out.Address, &out.Phone, &out.Email,
			&out.TaxNo, &out.BankName, &out.BankAccount, &out.Website, &out.LogoFileID, &out.SealFileID)
	if errors.Is(err, sql.ErrNoRows) {
		return CompanyProfile{}, nil
	}
	if err != nil {
		return CompanyProfile{}, fmt.Errorf("load company profile: %w", err)
	}
	return out, nil
}

// CompanyAsset is one live sys_company_asset row. The printing module only
// needs the stable code, display name and file reference.
type CompanyAsset struct {
	ID        int64
	Code      string
	Name      string
	FileID    int64
	SortOrder int
}

// CompanyAssets loads the tenant's named print images.
func (s *Store) CompanyAssets(ctx context.Context, tenantID int64) ([]CompanyAsset, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, code, name, file_id, sort_order
		FROM sys_company_asset
		WHERE tenant_id = ? AND deleted_at IS NULL
		ORDER BY sort_order, code, id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("load company assets: %w", err)
	}
	defer rows.Close()
	var out []CompanyAsset
	for rows.Next() {
		var a CompanyAsset
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.FileID, &a.SortOrder); err != nil {
			return nil, fmt.Errorf("scan company asset: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListTemplates returns templates for a doc type (or all when empty).
func (s *Store) ListTemplates(ctx context.Context, tenantID int64, docType string) ([]Template, error) {
	query := templateSelect + ` WHERE tenant_id = ? AND deleted_at IS NULL`
	args := []any{tenantID}
	if strings.TrimSpace(docType) != "" {
		query += ` AND doc_type = ?`
		args = append(args, strings.ToUpper(strings.TrimSpace(docType)))
	}
	query += ` ORDER BY doc_type, is_default DESC, id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()
	var out []Template
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTemplate loads one template by id.
func (s *Store) GetTemplate(ctx context.Context, tenantID, id int64) (*Template, error) {
	row := s.db.QueryRowContext(ctx, templateSelect+`
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id)
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// GetTemplateByCode loads one template by code.
func (s *Store) GetTemplateByCode(ctx context.Context, tenantID int64, code string) (*Template, error) {
	row := s.db.QueryRowContext(ctx, templateSelect+`
		WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL`, tenantID, code)
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// DefaultTemplate returns the active default template for a doc type.
func (s *Store) DefaultTemplate(ctx context.Context, tenantID int64, docType string) (*Template, error) {
	row := s.db.QueryRowContext(ctx, templateSelect+`
		WHERE tenant_id = ? AND doc_type = ? AND status = 'ACTIVE' AND is_default = 1
		  AND deleted_at IS NULL
		ORDER BY updated_at DESC, id DESC LIMIT 1`, tenantID, strings.ToUpper(docType))
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// FirstActiveTemplate is the last-resort fallback before built-in codes.
func (s *Store) FirstActiveTemplate(ctx context.Context, tenantID int64, docType string) (*Template, error) {
	row := s.db.QueryRowContext(ctx, templateSelect+`
		WHERE tenant_id = ? AND doc_type = ? AND status = 'ACTIVE' AND deleted_at IS NULL
		ORDER BY is_default DESC, updated_at DESC, id DESC LIMIT 1`, tenantID, strings.ToUpper(docType))
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// InsertTemplate creates a template and its version 1 snapshot.
func (s *Store) InsertTemplate(ctx context.Context, actor audit.Actor, t *Template) error {
	modelJSON, err := json.Marshal(t.Model)
	if err != nil {
		return fmt.Errorf("marshal template model: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin template insert: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := s.now.Now()
	t.CreatedAt, t.UpdatedAt = now, now
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_template
		    (id, tenant_id, code, name, doc_type, engine, model_json, page_size,
		     orientation, default_printer, status, current_version, is_default,
		     terms_id, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.TenantID, t.Code, t.Name, t.DocType, t.Engine, string(modelJSON),
		t.PageSize, t.Orientation, nullString(t.DefaultPrinter), t.Status,
		t.CurrentVersion, boolInt(t.IsDefault), nullInt64(t.TermsID), t.CreatedBy,
		now, now); err != nil {
		if isDuplicate(err) {
			return ErrDuplicateCode
		}
		return fmt.Errorf("insert template: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_template_version
		    (id, tenant_id, template_id, version_no, model_json, change_note, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ids.Next(), t.TenantID, t.ID, t.CurrentVersion, string(modelJSON),
		"initial version", t.CreatedBy, now); err != nil {
		return fmt.Errorf("insert template version: %w", err)
	}
	if t.IsDefault {
		if err := clearDefaultTemplates(ctx, tx, t.TenantID, t.DocType, t.ID); err != nil {
			return err
		}
		if err := ensureDefaultBinding(ctx, tx, s.ids, t, now); err != nil {
			return err
		}
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "doc_template", EntityID: t.ID,
		After: toTemplateDTO(*t),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit template insert: %w", err)
	}
	return nil
}

// UpdateTemplate writes a new version and (optionally) makes it default.
func (s *Store) UpdateTemplate(ctx context.Context, actor audit.Actor, t *Template, before Template, changeNote string) error {
	modelJSON, err := json.Marshal(t.Model)
	if err != nil {
		return fmt.Errorf("marshal template model: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin template update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now.Now()
	res, err := tx.ExecContext(ctx, `
		UPDATE doc_template
		SET name = ?, status = ?, model_json = ?, page_size = ?, orientation = ?,
		    default_printer = ?, current_version = ?, is_default = ?, terms_id = ?,
		    updated_at = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		t.Name, t.Status, string(modelJSON), t.PageSize, t.Orientation,
		nullString(t.DefaultPrinter), t.CurrentVersion, boolInt(t.IsDefault),
		nullInt64(t.TermsID), now, t.TenantID, t.ID)
	if err != nil {
		return fmt.Errorf("update template: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if changeNote == "" {
		changeNote = "template updated"
	}
	if len(changeNote) > 500 {
		changeNote = changeNote[:500]
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_template_version
		    (id, tenant_id, template_id, version_no, model_json, change_note, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ids.Next(), t.TenantID, t.ID, t.CurrentVersion, string(modelJSON),
		changeNote, t.CreatedBy, now); err != nil {
		return fmt.Errorf("insert template version: %w", err)
	}
	if t.IsDefault {
		if err := clearDefaultTemplates(ctx, tx, t.TenantID, t.DocType, t.ID); err != nil {
			return err
		}
		if err := clearDefaultBindings(ctx, tx, t.TenantID, t.DocType); err != nil {
			return err
		}
		if err := ensureDefaultBinding(ctx, tx, s.ids, t, now); err != nil {
			return err
		}
	}
	t.UpdatedAt = now
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "doc_template", EntityID: t.ID,
		Before: toTemplateDTO(before), After: toTemplateDTO(*t),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit template update: %w", err)
	}
	return nil
}

// DeleteTemplate soft-deletes a template and appends an audit row.
func (s *Store) DeleteTemplate(ctx context.Context, actor audit.Actor, tenantID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin template delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, templateSelect+`
		WHERE t.tenant_id = ? AND t.id = ? AND t.deleted_at IS NULL`, tenantID, id)
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	now := s.now.Now()
	res, err := tx.ExecContext(ctx, `
		UPDATE doc_template SET deleted_at = ?, is_default = 0, updated_at = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, now, now, tenantID, id)
	if err != nil {
		return fmt.Errorf("delete template: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: auditActionDelete, EntityType: "doc_template", EntityID: id,
		Before: toTemplateDTO(t),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit template delete: %w", err)
	}
	return nil
}

func clearDefaultTemplates(ctx context.Context, tx *sql.Tx, tenantID int64, docType string, keepID int64) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE doc_template SET is_default = 0
		WHERE tenant_id = ? AND doc_type = ? AND id <> ? AND is_default = 1`,
		tenantID, docType, keepID); err != nil {
		return fmt.Errorf("clear default templates: %w", err)
	}
	return nil
}

func clearDefaultBindings(ctx context.Context, tx *sql.Tx, tenantID int64, docType string) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE doc_template_binding SET is_default = 0
		WHERE tenant_id = ? AND doc_type = ? AND is_default = 1`,
		tenantID, docType); err != nil {
		return fmt.Errorf("clear default bindings: %w", err)
	}
	return nil
}

// ensureDefaultBinding inserts or promotes the default binding for t.
func ensureDefaultBinding(ctx context.Context, tx *sql.Tx, ids *idgen.Generator, t *Template, now time.Time) error {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM doc_template_binding
		WHERE tenant_id = ? AND template_id = ? AND doc_type = ?
		  AND partner_id IS NULL AND partner_type IS NULL
		LIMIT 1`, t.TenantID, t.ID, t.DocType).Scan(&id)
	if err == nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE doc_template_binding SET is_default = 1 WHERE id = ?`, id); err != nil {
			return fmt.Errorf("promote default binding: %w", err)
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("find default binding: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_template_binding
		    (id, tenant_id, template_id, doc_type, partner_id, partner_type, priority, is_default)
		VALUES (?, ?, ?, ?, NULL, NULL, 100, 1)`,
		ids.Next(), t.TenantID, t.ID, t.DocType); err != nil {
		return fmt.Errorf("insert default binding: %w", err)
	}
	return nil
}

// ResolvePartnerBinding returns the highest-priority active template bound to
// a specific partner.
func (s *Store) ResolvePartnerBinding(ctx context.Context, tenantID int64, docType string, partnerID int64) (*Template, error) {
	return s.resolveBinding(ctx, tenantID, docType, `b.partner_id = ?`, partnerID)
}

// ResolvePartnerTypeBinding returns the highest-priority active template bound
// to a partner type.
func (s *Store) ResolvePartnerTypeBinding(ctx context.Context, tenantID int64, docType, partnerType string) (*Template, error) {
	return s.resolveBinding(ctx, tenantID, docType, `b.partner_type = ?`, partnerType)
}

// ResolveDefaultBinding returns the active default binding for a doc type.
func (s *Store) ResolveDefaultBinding(ctx context.Context, tenantID int64, docType string) (*Template, error) {
	return s.resolveBinding(ctx, tenantID, docType, `b.is_default = 1`)
}

func (s *Store) resolveBinding(ctx context.Context, tenantID int64, docType, condition string, args ...any) (*Template, error) {
	query := templateSelect + `
		JOIN doc_template_binding b
		  ON b.template_id = t.id AND b.tenant_id = t.tenant_id
		WHERE t.tenant_id = ? AND t.doc_type = ? AND t.status = 'ACTIVE' AND t.deleted_at IS NULL
		  AND b.tenant_id = ? AND b.doc_type = ? AND ` + condition + `
		ORDER BY b.priority, b.id LIMIT 1`
	all := make([]any, 0, 4+len(args))
	all = append(all, tenantID, strings.ToUpper(docType), tenantID, strings.ToUpper(docType))
	all = append(all, args...)
	row := s.db.QueryRowContext(ctx, query, all...)
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListBindings returns bindings, optionally filtered by doc type.
func (s *Store) ListBindings(ctx context.Context, tenantID int64, docType string) ([]Binding, error) {
	query := `
		SELECT b.id, b.tenant_id, b.template_id, t.code, t.name, b.doc_type,
		       b.partner_id, b.partner_type, b.priority, b.is_default
		FROM doc_template_binding b
		JOIN doc_template t ON t.id = b.template_id AND t.tenant_id = b.tenant_id
		WHERE b.tenant_id = ? AND t.deleted_at IS NULL`
	args := []any{tenantID}
	if strings.TrimSpace(docType) != "" {
		query += ` AND b.doc_type = ?`
		args = append(args, strings.ToUpper(strings.TrimSpace(docType)))
	}
	query += ` ORDER BY b.doc_type, b.priority, b.id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list bindings: %w", err)
	}
	defer rows.Close()
	var out []Binding
	for rows.Next() {
		b, err := scanBinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBinding loads one binding.
func (s *Store) GetBinding(ctx context.Context, tenantID, id int64) (*Binding, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT b.id, b.tenant_id, b.template_id, t.code, t.name, b.doc_type,
		       b.partner_id, b.partner_type, b.priority, b.is_default
		FROM doc_template_binding b
		JOIN doc_template t ON t.id = b.template_id AND t.tenant_id = b.tenant_id
		WHERE b.tenant_id = ? AND b.id = ? AND t.deleted_at IS NULL`, tenantID, id)
	b, err := scanBinding(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// InsertBinding creates a binding.
func (s *Store) InsertBinding(ctx context.Context, actor audit.Actor, b *Binding) error {
	b.ID = s.ids.Next()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin binding insert: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if b.IsDefault {
		if err := clearDefaultBindings(ctx, tx, b.TenantID, b.DocType); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_template_binding
		    (id, tenant_id, template_id, doc_type, partner_id, partner_type, priority, is_default)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.TenantID, b.TemplateID, b.DocType, nullInt64(b.PartnerID),
		nullStringPtr(b.PartnerType), b.Priority, boolInt(b.IsDefault)); err != nil {
		return fmt.Errorf("insert binding: %w", err)
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "doc_template_binding", EntityID: b.ID,
		After: toBindingDTO(*b),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit binding insert: %w", err)
	}
	return nil
}

// UpdateBinding updates a binding.
func (s *Store) UpdateBinding(ctx context.Context, actor audit.Actor, b *Binding, before Binding) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin binding update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if b.IsDefault {
		if err := clearDefaultBindings(ctx, tx, b.TenantID, b.DocType); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE doc_template_binding
		SET template_id = ?, doc_type = ?, partner_id = ?, partner_type = ?,
		    priority = ?, is_default = ?
		WHERE tenant_id = ? AND id = ?`,
		b.TemplateID, b.DocType, nullInt64(b.PartnerID), nullStringPtr(b.PartnerType),
		b.Priority, boolInt(b.IsDefault), b.TenantID, b.ID)
	if err != nil {
		return fmt.Errorf("update binding: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "doc_template_binding", EntityID: b.ID,
		Before: toBindingDTO(before), After: toBindingDTO(*b),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit binding update: %w", err)
	}
	return nil
}

// DeleteBinding removes a binding and appends an audit row.
func (s *Store) DeleteBinding(ctx context.Context, actor audit.Actor, tenantID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin binding delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	before, err := getBindingTx(ctx, tx, tenantID, id)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
		DELETE FROM doc_template_binding WHERE tenant_id = ? AND id = ?`, tenantID, id)
	if err != nil {
		return fmt.Errorf("delete binding: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: auditActionDelete, EntityType: "doc_template_binding", EntityID: id,
		Before: toBindingDTO(before),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit binding delete: %w", err)
	}
	return nil
}

func getBindingTx(ctx context.Context, tx *sql.Tx, tenantID, id int64) (Binding, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT b.id, b.tenant_id, b.template_id, t.code, t.name, b.doc_type,
		       b.partner_id, b.partner_type, b.priority, b.is_default
		FROM doc_template_binding b
		JOIN doc_template t ON t.id = b.template_id AND t.tenant_id = b.tenant_id
		WHERE b.tenant_id = ? AND b.id = ? AND t.deleted_at IS NULL`, tenantID, id)
	b, err := scanBinding(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Binding{}, ErrNotFound
	}
	if err != nil {
		return Binding{}, err
	}
	return b, nil
}

// InsertPrintLog appends one print audit row. Failures are logged too.
func (s *Store) InsertPrintLog(ctx context.Context, entry PrintLog) error {
	var pageCount any
	if entry.PageCount != nil {
		pageCount = *entry.PageCount
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO doc_print_log
		    (id, tenant_id, user_id, template_id, template_version, doc_type,
		     doc_id, doc_no, copies, page_count, result, error_message, ip, device,
		     file_name, file_path, trigger_source, sha256, size_bytes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ids.Next(), entry.TenantID, entry.UserID, entry.TemplateID,
		entry.TemplateVersion, entry.DocType, entry.DocID, entry.DocNo,
		entry.Copies, pageCount, entry.Result, nullString(entry.ErrorMessage),
		nullString(entry.IP), nullString(entry.Device), nullString(entry.FileName),
		nullString(entry.FilePath), nullString(entry.TriggerSource),
		nullString(entry.SHA256), entry.SizeBytes, s.now.Now()); err != nil {
		return fmt.Errorf("insert print log: %w", err)
	}
	return nil
}

// GetPrintLog loads one tenant-scoped print log, including archive metadata.
func (s *Store) GetPrintLog(ctx context.Context, tenantID, id int64) (*PrintLog, error) {
	var l PrintLog
	var pageCount sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT l.id, l.tenant_id, l.user_id, COALESCE(u.display_name, ''),
		       l.template_id, COALESCE(t.name, ''), l.template_version, l.doc_type,
		       l.doc_id, l.doc_no, l.copies, l.page_count, l.result,
		       COALESCE(l.error_message, ''), COALESCE(l.ip, ''), COALESCE(l.device, ''),
		       COALESCE(l.file_name, ''), COALESCE(l.file_path, ''),
		       COALESCE(l.trigger_source, ''), COALESCE(l.sha256, ''), COALESCE(l.size_bytes, 0),
		       l.created_at
		FROM doc_print_log l
		LEFT JOIN sys_user u ON u.id = l.user_id AND u.tenant_id = l.tenant_id
		LEFT JOIN doc_template t ON t.id = l.template_id AND t.tenant_id = l.tenant_id
		WHERE l.tenant_id = ? AND l.id = ?`, tenantID, id).
		Scan(&l.ID, &l.TenantID, &l.UserID, &l.UserName, &l.TemplateID,
			&l.TemplateName, &l.TemplateVersion, &l.DocType, &l.DocID, &l.DocNo,
			&l.Copies, &pageCount, &l.Result, &l.ErrorMessage, &l.IP, &l.Device,
			&l.FileName, &l.FilePath, &l.TriggerSource, &l.SHA256, &l.SizeBytes,
			&l.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get print log: %w", err)
	}
	if pageCount.Valid {
		n := int(pageCount.Int64)
		l.PageCount = &n
	}
	return &l, nil
}

// ListPrintLogs returns a page of print logs and the total count.
func (s *Store) ListPrintLogs(ctx context.Context, tenantID int64, userID int64, docType string, docID int64, limit, offset int) ([]PrintLog, int64, error) {
	where := ` WHERE l.tenant_id = ?`
	args := []any{tenantID}
	if userID > 0 {
		where += ` AND l.user_id = ?`
		args = append(args, userID)
	}
	if strings.TrimSpace(docType) != "" {
		where += ` AND l.doc_type = ?`
		args = append(args, strings.ToUpper(strings.TrimSpace(docType)))
	}
	if docID > 0 {
		where += ` AND l.doc_id = ?`
		args = append(args, docID)
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_print_log l`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count print logs: %w", err)
	}
	query := `
		SELECT l.id, l.tenant_id, l.user_id, COALESCE(u.display_name, ''),
		       l.template_id, COALESCE(t.name, ''), l.template_version, l.doc_type,
		       l.doc_id, l.doc_no, l.copies, l.page_count, l.result,
		       COALESCE(l.error_message, ''), COALESCE(l.ip, ''), COALESCE(l.device, ''),
		       COALESCE(l.file_name, ''), COALESCE(l.file_path, ''),
		       COALESCE(l.trigger_source, ''), COALESCE(l.sha256, ''), COALESCE(l.size_bytes, 0),
		       l.created_at
		FROM doc_print_log l
		LEFT JOIN sys_user u ON u.id = l.user_id AND u.tenant_id = l.tenant_id
		LEFT JOIN doc_template t ON t.id = l.template_id AND t.tenant_id = l.tenant_id
		` + where + `
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list print logs: %w", err)
	}
	defer rows.Close()
	var out []PrintLog
	for rows.Next() {
		var l PrintLog
		var pageCount sql.NullInt64
		if err := rows.Scan(&l.ID, &l.TenantID, &l.UserID, &l.UserName,
			&l.TemplateID, &l.TemplateName, &l.TemplateVersion, &l.DocType,
			&l.DocID, &l.DocNo, &l.Copies, &pageCount, &l.Result,
			&l.ErrorMessage, &l.IP, &l.Device, &l.FileName, &l.FilePath,
			&l.TriggerSource, &l.SHA256, &l.SizeBytes, &l.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan print log: %w", err)
		}
		if pageCount.Valid {
			n := int(pageCount.Int64)
			l.PageCount = &n
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

const templateSelect = `
	SELECT t.id, t.tenant_id, t.code, t.name, t.doc_type, t.engine, t.model_json,
	       t.page_size, t.orientation, COALESCE(t.default_printer, ''), t.status,
	       t.current_version, t.is_default, t.terms_id,
	       COALESCE((SELECT tm.name FROM doc_terms tm
	                 WHERE tm.id = t.terms_id AND tm.tenant_id = t.tenant_id
	                   AND tm.deleted_at IS NULL), ''),
	       t.created_by, t.created_at, t.updated_at
	FROM doc_template t`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTemplate(row rowScanner) (Template, error) {
	var t Template
	var modelJSON []byte
	var isDefault int
	var termsID sql.NullInt64
	if err := row.Scan(&t.ID, &t.TenantID, &t.Code, &t.Name, &t.DocType, &t.Engine,
		&modelJSON, &t.PageSize, &t.Orientation, &t.DefaultPrinter, &t.Status,
		&t.CurrentVersion, &isDefault, &termsID, &t.TermsName, &t.CreatedBy,
		&t.CreatedAt, &t.UpdatedAt); err != nil {
		return Template{}, err
	}
	if err := json.Unmarshal(modelJSON, &t.Model); err != nil {
		return Template{}, fmt.Errorf("decode template %d model: %w", t.ID, err)
	}
	t.IsDefault = isDefault == 1
	if termsID.Valid {
		v := termsID.Int64
		t.TermsID = &v
	}
	return t, nil
}

func scanBinding(row rowScanner) (Binding, error) {
	var b Binding
	var partnerID sql.NullInt64
	var partnerType sql.NullString
	var isDefault int
	if err := row.Scan(&b.ID, &b.TenantID, &b.TemplateID, &b.TemplateCode, &b.TemplateName,
		&b.DocType, &partnerID, &partnerType, &b.Priority, &isDefault); err != nil {
		return Binding{}, err
	}
	if partnerID.Valid {
		v := partnerID.Int64
		b.PartnerID = &v
	}
	if partnerType.Valid {
		v := partnerType.String
		b.PartnerType = &v
	}
	b.IsDefault = isDefault == 1
	return b, nil
}

func isDuplicate(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "1062")
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullInt64(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullStringPtr(v *string) any {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil
	}
	return strings.TrimSpace(*v)
}

func nullString(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}
