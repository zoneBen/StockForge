// Package dbmigrations embeds goose SQL migrations so the server binary is
// self-contained (docs/08 §5.5).
package dbmigrations

import "embed"

// FS contains the migrations directory.
//
//go:embed migrations/*.sql
var FS embed.FS
