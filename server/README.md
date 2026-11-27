# StockForge Server (Go)

M0 runnable skeleton of the StockForge ERP server: chi + huma v2, MySQL 8,
goose migrations, Argon2id + JWT auth, the unified response envelope, document
metadata endpoints and the permission/field-policy foundations.

> Business modules (purchasing, sales, inventory posting, printing, ...) are
> intentionally not implemented yet. The structure follows `docs/08` and
> `docs/09`.

## Requirements

- Go 1.26+ (the checked-in `go.mod` currently requires the toolchain version
  pulled in by `huma v2`; local builds were verified with Go 1.27 on Windows)
- MySQL 8 for actually running the server (Docker or a local install). The
  skeleton also builds and tests without MySQL.

## Layout

```text
server/
├── cmd/stockforge-server/main.go   flags, wiring, graceful shutdown
├── internal/
│   ├── core/                       config, logging, database, httpx, apperr,
│   │                               authx, policy, idgen, clock
│   ├── meta/                       document-type registry + permission catalog
│   ├── modules/identity/           login, refresh rotation, me, capabilities
│   └── app/                        chi + huma wiring and middleware
├── db/
│   ├── migrations/00001_init.sql   embedded goose migration
│   └── queries/identity/*.sql      sqlc sources (generation not run yet)
├── api/openapi.json                generated snapshot (committed)
├── sqlc.yaml
└── config.example.yaml
```

## Configuration

Priority: `STOCKFORGE_*` environment variables > YAML file > defaults.

```bash
cp config.example.yaml config.yaml
export STOCKFORGE_DATABASE_DSN='stockforge:change_me@tcp(127.0.0.1:3306)/stockforge?parseTime=true&loc=UTC&time_zone=%27%2B00%3A00%27'
export STOCKFORGE_AUTH_JWT_SECRET='replace-with-at-least-32-random-characters'
```

Useful environment overrides:

| Variable | Meaning |
|---|---|
| `STOCKFORGE_SERVER_BIND` | listen address, default `127.0.0.1:8080` |
| `STOCKFORGE_DATABASE_DSN` | MySQL DSN, must contain `parseTime=true` |
| `STOCKFORGE_DATABASE_MAX_OPEN` | pool size, default 20 |
| `STOCKFORGE_DATABASE_CONN_MAX_LIFETIME` | Go duration, default `30m` |
| `STOCKFORGE_AUTH_JWT_SECRET` | HS256 secret, at least 32 chars |
| `STOCKFORGE_AUTH_ACCESS_TTL_MINUTES` | default 30 |
| `STOCKFORGE_AUTH_REFRESH_TTL_DAYS` | default 14 |
| `STOCKFORGE_LOG_LEVEL` | `debug` / `info` / `warn` / `error` |
| `STOCKFORGE_IDGEN_NODE` | Snowflake node 0-1023, default 1 |

`--dump-openapi` only requires `server.bind` and a valid `idgen.node`, so it
works without a database or JWT secret.

## Run

```bash
cd server

# 1. compile and test
gofmt -w .
go vet ./...
go build ./...
go test ./...

# 2. write the OpenAPI snapshot (no DB needed)
go run ./cmd/stockforge-server --dump-openapi --config config.example.yaml

# 3. migrate only
go run ./cmd/stockforge-server --config config.yaml --migrate-only

# 4. normal start: migrate + seed + serve
go run ./cmd/stockforge-server --config config.yaml
```

Startup order: load/validate config -> open and ping MySQL -> apply embedded
goose migrations under `GET_LOCK('stockforge_migrate', 30)` -> seed when
`sys_user` is empty -> serve HTTP -> graceful shutdown on Ctrl+C/SIGTERM.

## Seed account

When `sys_user` is empty the server creates:

- tenant `1`
- admin role `admin` with every permission in `internal/meta/permissions.go`
- user `admin` / `Admin@12345` (Argon2id hashed at runtime)
- `must_change_password = 1` (returned by login and `/api/v1/me`)

> The seed password is a documented development credential. A change-password
> endpoint is not part of M0 yet.

## Migrations

- SQL lives in `db/migrations/` and is embedded via `db/embed.go`.
- `00001_init.sql` creates the identity/permission tables, platform tables and
  the core master-data, document, inventory and finance tables from `docs/03`
  plus `sys_refresh_token` / `sys_idempotency` from `docs/08 §6.7`.
- Migrations are forward-only. Add a new timestamped file (`00002_...sql`)
  instead of editing an applied migration; ship a compensating script for
  rollbacks.
- All ids are application-generated `BIGINT`; times are `DATETIME(3)` UTC;
  money is `DECIMAL`; soft delete uses `deleted_at`.

## API

All JSON responses use the envelope:

```json
{ "data": { }, "meta": { "trace_id": "..." } }
{ "error": { "code": "NOT_FOUND", "message": "...", "details": [], "trace_id": "..." } }
```

Implemented endpoints:

| Method | Path | Auth |
|---|---|---|
| GET | `/healthz` | public |
| GET | `/readyz` | public |
| GET | `/api/v1/meta` | public |
| GET | `/api/v1/meta/document-types` | `meta.document_type.view` |
| GET | `/api/v1/meta/document-types/{doc_type}` | `meta.document_type.view` |
| POST | `/api/v1/auth/login` | public |
| POST | `/api/v1/auth/refresh` | refresh token in body |
| POST | `/api/v1/auth/logout` | refresh token in body |
| GET | `/api/v1/me` | bearer |
| GET | `/api/v1/me/capabilities` | bearer |

- Bearer access tokens live 30 minutes; refresh tokens live 14 days and rotate
  on every refresh. Only SHA-256 token hashes are stored.
- IDs are strings in JSON; money/quantity values are strings in DTOs.
- Document types: `PURCHASE_RECEIPT`, `SALES_DELIVERY`, `OTHER_IN`,
  `OTHER_OUT`. Metadata is filtered by the caller's permissions and field
  policies; `HIDDEN` field-policy fields are removed from the metadata.

## Regenerate OpenAPI

```bash
cd server
go run ./cmd/stockforge-server --dump-openapi --config config.example.yaml
# writes ./api/openapi.json
```

The command never touches MySQL. The output is committed and is the source for
`contracts/` generation (owned by another workstream).

## sqlc

`sqlc.yaml` and `db/queries/identity/*.sql` are committed for the future
generated repository layer. sqlc was **not** installed in this environment, so
`internal/dbgen` is intentionally absent and the M0 identity store uses
handwritten `database/sql` in `internal/modules/identity/store.go`.

To generate later:

```bash
go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
cd server
sqlc generate
```

Generated files under `internal/dbgen` must never be edited by hand.

## Tests

```bash
cd server
go test ./...
```

Covered without MySQL:

- `internal/core/policy` — HIDDEN/MASKED projection including nested structs,
  slices and nil pointers
- `internal/core/authx` — Argon2id hash/verify and JWT issue/parse/expiry/type
- `internal/core/httpx` — error code/status mapping, error envelope, huma error
  hook conversion, pagination bounds
- `internal/app` — httptest coverage for `/healthz`, `/readyz`,
  `/api/v1/meta`, document-type list/get, auth requirement, 404 mapping and
  field-policy filtering (no database)

## Known M0 limitations / next steps

- Only the identity module has handlers; business modules are directories to
  be added in later milestones.
- The metadata `must_change_password` value is exposed but no change-password
  endpoint exists yet.
- Idempotency keys, audit writes, rate limiting, CORS, refresh-token cleanup
  jobs and integration tests against MySQL (`testcontainers-go`) are not wired.
- MySQL-specific DDL has not been executed in CI here (MySQL was unavailable);
  the SQL is written for MySQL 8 / InnoDB / utf8mb4.
