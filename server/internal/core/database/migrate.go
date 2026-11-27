package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3"

	dbmigrations "stockforge/server/db"
)

const migrationLockName = "stockforge_migrate"

// Migrate runs embedded goose migrations. A MySQL named lock prevents two
// server instances from migrating concurrently (docs/08 §5.5).
func Migrate(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("migrate: database is nil")
	}

	var acquired sql.NullInt64
	if err := db.QueryRowContext(ctx, "SELECT GET_LOCK(?, 30)", migrationLockName).Scan(&acquired); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	if !acquired.Valid || acquired.Int64 != 1 {
		return errors.New("could not acquire migration lock (another instance may be migrating)")
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), "SELECT RELEASE_LOCK(?)", migrationLockName)
	}()

	goose.SetBaseFS(dbmigrations.FS)
	if err := goose.SetDialect("mysql"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	goose.SetLogger(goose.NopLogger())

	if err := goose.UpContext(ctx, db, "migrations"); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}
	return nil
}
