package masterdata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

// ErrNotFound is returned when a master-data row does not exist or is out of
// scope.
var ErrNotFound = errors.New("masterdata: not found")

// ErrDuplicate is returned when a unique key is violated.
var ErrDuplicate = errors.New("masterdata: duplicate")

// ErrCycle is returned when re-parenting a category would create a cycle.
var ErrCycle = errors.New("masterdata: category cycle")

// maxCategoryParentHops bounds parent-chain traversal during cycle checks.
const maxCategoryParentHops = 100

// Store is the master-data repository.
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

// ListUnits returns units with pagination.
func (s *Store) ListUnits(ctx context.Context, tenantID int64, page httpx.Pagination) ([]UnitDTO, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM md_unit WHERE tenant_id = ? AND deleted_at IS NULL`,
		tenantID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count units: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, decimals
		FROM md_unit
		WHERE tenant_id = ? AND deleted_at IS NULL
		ORDER BY id
		LIMIT ? OFFSET ?`, tenantID, page.PageSize, page.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("list units: %w", err)
	}
	defer rows.Close()
	out := make([]UnitDTO, 0, page.PageSize)
	for rows.Next() {
		var (
			id       int64
			name     string
			decimals int
		)
		if err := rows.Scan(&id, &name, &decimals); err != nil {
			return nil, 0, fmt.Errorf("scan unit: %w", err)
		}
		out = append(out, UnitDTO{ID: idString(id), Name: name, Decimals: decimals})
	}
	return out, total, rows.Err()
}

// CreateUnit inserts a unit and appends an audit row.
func (s *Store) CreateUnit(ctx context.Context, actor audit.Actor, name string, decimals int) (*UnitDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create unit: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	id := s.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_unit (id, tenant_id, name, decimals)
		VALUES (?, ?, ?, ?)`, id, actor.TenantID, name, decimals); err != nil {
		return nil, wrapDB(err, "insert unit")
	}
	dto := &UnitDTO{ID: idString(id), Name: name, Decimals: decimals}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "md_unit", EntityID: id, After: dto,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create unit: %w", err)
	}
	return dto, nil
}

// UpdateUnit updates a unit and appends an audit row. The current row is loaded
// inside the transaction and ErrNotFound is returned when it is missing.
func (s *Store) UpdateUnit(ctx context.Context, actor audit.Actor, id int64, name string, decimals int) (*UnitDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update unit: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	before, err := getUnitTx(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE md_unit
		SET name = ?, decimals = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		name, decimals, actor.TenantID, id); err != nil {
		return nil, wrapDB(err, "update unit")
	}
	after := &UnitDTO{ID: idString(id), Name: name, Decimals: decimals}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "md_unit", EntityID: id, Before: before, After: after,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update unit: %w", err)
	}
	return after, nil
}

func getUnitTx(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*UnitDTO, error) {
	var (
		name     string
		decimals int
	)
	err := tx.QueryRowContext(ctx, `
		SELECT name, decimals FROM md_unit
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL
		FOR UPDATE`, tenantID, id).Scan(&name, &decimals)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load unit: %w", err)
	}
	return &UnitDTO{ID: idString(id), Name: name, Decimals: decimals}, nil
}

// UnitExists reports whether a live unit exists.
func (s *Store) UnitExists(ctx context.Context, tenantID, id int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM md_unit WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		tenantID, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check unit: %w", err)
	}
	return true, nil
}

// ListCategories returns categories with pagination.
func (s *Store) ListCategories(ctx context.Context, tenantID int64, page httpx.Pagination) ([]CategoryDTO, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM md_category WHERE tenant_id = ? AND deleted_at IS NULL`,
		tenantID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count categories: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, parent_id, name, sort_no
		FROM md_category
		WHERE tenant_id = ? AND deleted_at IS NULL
		ORDER BY sort_no, id
		LIMIT ? OFFSET ?`, tenantID, page.PageSize, page.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()
	out := make([]CategoryDTO, 0, page.PageSize)
	for rows.Next() {
		var (
			id       int64
			parentID sql.NullInt64
			name     string
			sortNo   int
		)
		if err := rows.Scan(&id, &parentID, &name, &sortNo); err != nil {
			return nil, 0, fmt.Errorf("scan category: %w", err)
		}
		out = append(out, CategoryDTO{
			ID:       idString(id),
			ParentID: int64Ptr(parentID),
			Name:     name,
			SortNo:   sortNo,
		})
	}
	return out, total, rows.Err()
}

// CreateCategory inserts a category and appends an audit row.
func (s *Store) CreateCategory(ctx context.Context, actor audit.Actor, name string, parentID int64, sortNo int) (*CategoryDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create category: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if parentID != 0 {
		var one int
		err := tx.QueryRowContext(ctx, `
			SELECT 1 FROM md_category
			WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
			actor.TenantID, parentID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("check parent category: %w", err)
		}
	}

	id := s.ids.Next()
	var parent any
	if parentID != 0 {
		parent = parentID
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_category (id, tenant_id, parent_id, name, sort_no)
		VALUES (?, ?, ?, ?, ?)`, id, actor.TenantID, parent, name, sortNo); err != nil {
		return nil, wrapDB(err, "insert category")
	}
	dto := &CategoryDTO{ID: idString(id), ParentID: int64PtrFromInt(parentID), Name: name, SortNo: sortNo}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "md_category", EntityID: id, After: dto,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create category: %w", err)
	}
	return dto, nil
}

// UpdateCategory updates a category and appends an audit row. The current row
// is loaded inside the transaction; the parent must exist and re-parenting must
// not create a cycle.
func (s *Store) UpdateCategory(ctx context.Context, actor audit.Actor, id int64, name string, parentID int64, sortNo int) (*CategoryDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update category: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	before, err := getCategoryTx(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, err
	}
	if parentID != 0 {
		exists, err := categoryExistsTx(ctx, tx, actor.TenantID, parentID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, ErrNotFound
		}
		cycle, err := categoryCycle(ctx, id, parentID, func(ctx context.Context, current int64) (int64, bool, error) {
			return categoryParentTx(ctx, tx, actor.TenantID, current)
		})
		if err != nil {
			return nil, err
		}
		if cycle {
			return nil, ErrCycle
		}
	}
	var parent any
	if parentID != 0 {
		parent = parentID
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE md_category
		SET parent_id = ?, name = ?, sort_no = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		parent, name, sortNo, actor.TenantID, id); err != nil {
		return nil, wrapDB(err, "update category")
	}
	after := &CategoryDTO{ID: idString(id), ParentID: int64PtrFromInt(parentID), Name: name, SortNo: sortNo}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "md_category", EntityID: id, Before: before, After: after,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update category: %w", err)
	}
	return after, nil
}

func getCategoryTx(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*CategoryDTO, error) {
	var (
		parentID sql.NullInt64
		name     string
		sortNo   int
	)
	err := tx.QueryRowContext(ctx, `
		SELECT parent_id, name, sort_no FROM md_category
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL
		FOR UPDATE`, tenantID, id).Scan(&parentID, &name, &sortNo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load category: %w", err)
	}
	return &CategoryDTO{ID: idString(id), ParentID: int64Ptr(parentID), Name: name, SortNo: sortNo}, nil
}

func categoryExistsTx(ctx context.Context, tx *sql.Tx, tenantID, id int64) (bool, error) {
	var one int
	err := tx.QueryRowContext(ctx, `
		SELECT 1 FROM md_category
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check parent category: %w", err)
	}
	return true, nil
}

func categoryParentTx(ctx context.Context, tx *sql.Tx, tenantID, id int64) (int64, bool, error) {
	var parent sql.NullInt64
	err := tx.QueryRowContext(ctx, `
		SELECT parent_id FROM md_category
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id).Scan(&parent)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("load category parent: %w", err)
	}
	if !parent.Valid {
		return 0, true, nil
	}
	return parent.Int64, true, nil
}

// categoryParentLookup resolves the parent of a category. found is false when
// the category is missing; a root category returns parentID 0 and found true.
type categoryParentLookup func(ctx context.Context, id int64) (parentID int64, found bool, err error)

// categoryCycle reports whether putting targetID under parentID would create a
// cycle. It walks parentID's ancestor chain for up to maxCategoryParentHops and
// rejects the move (returns true) both when targetID appears and when the chain
// exceeds the bound.
func categoryCycle(ctx context.Context, targetID, parentID int64, parentOf categoryParentLookup) (bool, error) {
	current := parentID
	for hops := 0; hops < maxCategoryParentHops; hops++ {
		if current == targetID {
			return true, nil
		}
		if current == 0 {
			return false, nil
		}
		next, found, err := parentOf(ctx, current)
		if err != nil {
			return false, err
		}
		if !found {
			return false, nil
		}
		current = next
	}
	return true, nil
}

// CategoryExists reports whether a live category exists.
func (s *Store) CategoryExists(ctx context.Context, tenantID, id int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM md_category WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		tenantID, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check category: %w", err)
	}
	return true, nil
}

// ProductCodeTaken reports whether code is used by another product.
func (s *Store) ProductCodeTaken(ctx context.Context, tenantID int64, code string, excludeID int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1 FROM md_product
		WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL AND id <> ?`,
		tenantID, code, excludeID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check product code: %w", err)
	}
	return true, nil
}

// WarehouseCodeTaken reports whether code is used by another warehouse.
func (s *Store) WarehouseCodeTaken(ctx context.Context, tenantID int64, code string, excludeID int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1 FROM md_warehouse
		WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL AND id <> ?`,
		tenantID, code, excludeID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check warehouse code: %w", err)
	}
	return true, nil
}

// PartnerCodeTaken reports whether code is used by another partner.
func (s *Store) PartnerCodeTaken(ctx context.Context, tenantID int64, code string, excludeID int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1 FROM md_partner
		WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL AND id <> ?`,
		tenantID, code, excludeID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check partner code: %w", err)
	}
	return true, nil
}

func wrapDB(err error, action string) error {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return ErrDuplicate
	}
	return fmt.Errorf("%s: %w", action, err)
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }

func int64Ptr(v sql.NullInt64) *string {
	if !v.Valid {
		return nil
	}
	s := strconv.FormatInt(v.Int64, 10)
	return &s
}

func int64PtrFromInt(v int64) *string {
	if v == 0 {
		return nil
	}
	s := strconv.FormatInt(v, 10)
	return &s
}

func strPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func nullString(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func likeArg(q string) string { return "%" + strings.TrimSpace(q) + "%" }

// appendInClause adds "col IN (...)" or "1 = 0" for an empty restricted scope.
func appendInClause(where *[]string, args *[]any, col string, ids []string, restricted bool) {
	if !restricted {
		return
	}
	if len(ids) == 0 {
		*where = append(*where, "1 = 0")
		return
	}
	placeholders := make([]string, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		*args = append(*args, id)
	}
	*where = append(*where, col+" IN ("+strings.Join(placeholders, ",")+")")
}
