package masterdata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
)

// ListPartners returns partners filtered by scope and query options.
func (s *Store) ListPartners(ctx context.Context, tenantID int64, partnerIDs []string, restricted bool, f PartnerListFilter, page httpx.Pagination) ([]PartnerDTO, int64, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL"}
	args := []any{tenantID}
	appendInClause(&where, &args, "id", partnerIDs, restricted)
	if f.PartnerType != "" {
		where = append(where, "partner_type = ?")
		args = append(args, f.PartnerType)
	}
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(code LIKE ? OR name LIKE ? OR contact LIKE ? OR phone LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if f.Enabled != nil {
		where = append(where, "enabled = ?")
		args = append(args, boolToInt(*f.Enabled))
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM md_partner"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count partners: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, code, name, partner_type, enabled, contact, phone, address,
		       tax_no, bank_name, bank_account, credit_limit, payment_days, custom_fields
		FROM md_partner`+whereSQL+`
		ORDER BY id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list partners: %w", err)
	}
	defer rows.Close()
	out := make([]PartnerDTO, 0, page.PageSize)
	for rows.Next() {
		dto, err := scanPartner(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, dto)
	}
	return out, total, rows.Err()
}

// GetPartner loads one partner, or ErrNotFound.
func (s *Store) GetPartner(ctx context.Context, tenantID, id int64) (*PartnerDTO, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, code, name, partner_type, enabled, contact, phone, address,
		       tax_no, bank_name, bank_account, credit_limit, payment_days, custom_fields
		FROM md_partner
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id)
	dto, err := scanPartner(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

// CreatePartner inserts a partner and appends an audit row.
func (s *Store) CreatePartner(ctx context.Context, actor audit.Actor, in PartnerInput) (*PartnerDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create partner: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	custom, err := marshalJSON(in.CustomFields)
	if err != nil {
		return nil, err
	}
	id := s.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_partner
		    (id, tenant_id, code, name, partner_type, enabled, contact, phone, address,
		     tax_no, bank_name, bank_account, credit_limit, payment_days, custom_fields)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, actor.TenantID, in.Code, in.Name, in.PartnerType, boolToInt(enabled),
		nullString(in.Contact), nullString(in.Phone), nullString(in.Address),
		nullString(in.TaxNo), nullString(in.BankName), nullString(in.BankAccount),
		dec.Format(in.CreditLimit, dec.ScaleAmount), in.PaymentDays, custom,
	); err != nil {
		return nil, wrapDB(err, "insert partner")
	}
	after, err := getPartnerTx(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "md_partner", EntityID: id, After: after,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create partner: %w", err)
	}
	return after, nil
}

// UpdatePartner updates a partner and appends an audit row.
func (s *Store) UpdatePartner(ctx context.Context, actor audit.Actor, id int64, before *PartnerDTO, in PartnerInput) (*PartnerDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update partner: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var enabled any
	if in.Enabled != nil {
		enabled = boolToInt(*in.Enabled)
	}
	custom, err := marshalJSON(in.CustomFields)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE md_partner
		SET code = ?, name = ?, partner_type = ?, enabled = COALESCE(?, enabled),
		    contact = ?, phone = ?, address = ?, tax_no = ?, bank_name = ?,
		    bank_account = ?, credit_limit = ?, payment_days = ?, custom_fields = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		in.Code, in.Name, in.PartnerType, enabled,
		nullString(in.Contact), nullString(in.Phone), nullString(in.Address),
		nullString(in.TaxNo), nullString(in.BankName), nullString(in.BankAccount),
		dec.Format(in.CreditLimit, dec.ScaleAmount), in.PaymentDays, custom,
		actor.TenantID, id)
	if err != nil {
		return nil, wrapDB(err, "update partner")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	after, err := getPartnerTx(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "md_partner", EntityID: id, Before: before, After: after,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update partner: %w", err)
	}
	return after, nil
}

func getPartnerTx(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*PartnerDTO, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT id, code, name, partner_type, enabled, contact, phone, address,
		       tax_no, bank_name, bank_account, credit_limit, payment_days, custom_fields
		FROM md_partner
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id)
	dto, err := scanPartner(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

func scanPartner(row scanner) (PartnerDTO, error) {
	var (
		id          int64
		code        string
		name        string
		partnerType string
		enabled     int
		contact     sql.NullString
		phone       sql.NullString
		address     sql.NullString
		taxNo       sql.NullString
		bankName    sql.NullString
		bankAccount sql.NullString
		credit      string
		paymentDays int
		custom      []byte
	)
	if err := row.Scan(&id, &code, &name, &partnerType, &enabled, &contact, &phone, &address,
		&taxNo, &bankName, &bankAccount, &credit, &paymentDays, &custom); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return PartnerDTO{}, sql.ErrNoRows
		}
		return PartnerDTO{}, fmt.Errorf("scan partner: %w", err)
	}
	creditDec, err := dec.FromDB(credit)
	if err != nil {
		return PartnerDTO{}, err
	}
	return PartnerDTO{
		ID:           idString(id),
		Code:         code,
		Name:         name,
		PartnerType:  partnerType,
		Enabled:      enabled == 1,
		Contact:      strPtr(contact),
		Phone:        strPtr(phone),
		Address:      strPtr(address),
		TaxNo:        strPtr(taxNo),
		BankName:     strPtr(bankName),
		BankAccount:  strPtr(bankAccount),
		CreditLimit:  dec.FormatAmount(creditDec),
		PaymentDays:  paymentDays,
		CustomFields: decodeJSON(custom),
	}, nil
}

func marshalJSON(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal json field: %w", err)
	}
	return b, nil
}

func decodeJSON(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}
