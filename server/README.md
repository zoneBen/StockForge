# StockForge Server (Go)

StockForge ERP server: chi + huma v2, MySQL 8, goose migrations, Argon2id +
JWT auth, the unified response envelope, data scopes, field masking and the M1
vertical slice: master data, purchase receipts and real inventory posting.
The structure follows `docs/08` and `docs/09`.

> M1 implements `masterdata`, `inventory` (posting + queries) and
> `purchasing` (PURCHASE_RECEIPT). Sales, manufacturing, finance and printing
> remain future milestones.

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
│   │                               authx, policy, dec, scope, audit, idgen, clock
│   ├── meta/                       document-type registry + permission catalog
│   ├── modules/identity/           login, refresh rotation, me, capabilities, seed
│   ├── modules/masterdata/         units, categories, warehouses, partners, products
│   ├── modules/inventory/           posting (moving average) + stock/ledger queries
│   ├── modules/purchasing/          PURCHASE_RECEIPT lifecycle
│   ├── demo/                        idempotent demo seed (--seed-demo)
│   └── app/                        chi + huma wiring and middleware
├── db/
│   ├── migrations/                 embedded goose migrations (00001-00003)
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

# 4. normal start: migrate + idempotent seed + serve
go run ./cmd/stockforge-server --config config.yaml

# 5. start with demo master data (units/category/warehouse/supplier/products/wh user)
go run ./cmd/stockforge-server --config config.yaml --seed-demo
```

Startup order: load/validate config -> open and ping MySQL -> apply embedded
goose migrations under `GET_LOCK('stockforge_migrate', 30)` -> upsert seed ->
optional demo seed (`--seed-demo`) -> serve HTTP -> graceful shutdown on
Ctrl+C/SIGTERM. `--seed-demo` still starts the server unless `--migrate-only`
is also set.

## Seed

Seeding is idempotent and now runs on every start (it no longer returns early
when users exist). It upserts:

- tenant `1`, the permission catalog, company profile and permission version
- role `admin` with every permission in `internal/meta/permissions.go`
- user `admin` / `Admin@12345` (created only if missing; an existing password
  is never overwritten) with `must_change_password = 1`
- built-in role `warehouse` with `meta.document_type.view`/`meta.enums.view`,
  view/create/edit permissions for master data and purchase receipts, and
  inventory view (no approve permission)
- data scope `ALL` for `masterdata.product`, `masterdata.partner`,
  `masterdata.warehouse`, `inventory.stock`, `inventory.ledger` and each
  document policy resource
- for `warehouse`: field policies masking `purchase_price`, `retail_price`,
  `wholesale_price`, `min_price`, `avg_cost`, `stock_amount`, `unit_cost`,
  `unit_price`, `amount`, `total_amount`, `discount_amount`, `tax_amount`
  (`gross_profit` is hidden)

`--seed-demo` additionally creates (only when missing):

- units `个` / `张` / `片` / `箱`, category `金属制品`
- warehouse `MAIN` (`主仓`, default), supplier `SUP-001` (`示例供应商`)
- products `FIN-BM-001`, `RAW-METAL-001`, `RAW-BOX-001`, `RAW-MANUAL-001`
  with default SKUs and purchase/retail prices
- user `wh` / `Warehouse@12345` with the `warehouse` role and
  `must_change_password = 1`

> Seed credentials are documented development data only. A change-password
> endpoint is not part of M1.

## Migrations

- SQL lives in `db/migrations/` and is embedded via `db/embed.go`.
- `00001_init.sql` creates the identity/permission tables, platform tables and
  the core master-data, document, inventory and finance tables from `docs/03`
  plus `sys_refresh_token` / `sys_idempotency` from `docs/08 §6.7`.
- `00002_m1_partner_enabled.sql` adds `md_partner.enabled` for the M1 partner
  list/create/update API.
- `00003_m1_posting_cycles.sql` adds `inv_stock_posting` and
  `inv_stock_ledger.posting_id` so each approve creates a posting cycle and
  unapprove/void reverses only that cycle.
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
| GET, POST | `/api/v1/units` | `masterdata.unit.view` / `masterdata.product.create` |
| GET, POST | `/api/v1/categories` | `masterdata.category.view` / `masterdata.product.create` |
| GET, POST | `/api/v1/warehouses` | `masterdata.warehouse.view` / `.create` |
| PUT | `/api/v1/warehouses/{id}` | `masterdata.warehouse.edit` |
| GET, POST | `/api/v1/partners` | `masterdata.partner.view` / `.create` |
| PUT | `/api/v1/partners/{id}` | `masterdata.partner.edit` |
| GET, POST | `/api/v1/products` | `masterdata.product.view` / `.create` |
| GET, PUT | `/api/v1/products/{id}` | `masterdata.product.view` / `.edit` |
| GET | `/api/v1/products/search?q=&barcode=` | `masterdata.product.view` |
| GET | `/api/v1/documents?doc_type=PURCHASE_RECEIPT&...` | `purchasing.purchase_receipt.view` |
| POST | `/api/v1/documents` | `purchasing.purchase_receipt.create` |
| GET, PUT | `/api/v1/documents/{id}` | `.view` / `.edit` |
| POST | `/api/v1/documents/{id}/submit` | `purchasing.purchase_receipt.edit` |
| POST | `/api/v1/documents/{id}/approve` | `purchasing.purchase_receipt.approve` |
| POST | `/api/v1/documents/{id}/unapprove` | `purchasing.purchase_receipt.approve` |
| POST | `/api/v1/documents/{id}/void` | `purchasing.purchase_receipt.void` |
| GET | `/api/v1/inventory/stock` | `inventory.stock.view` |
| GET | `/api/v1/inventory/ledger` | `inventory.ledger.view` |

- Bearer access tokens live 30 minutes; refresh tokens live 14 days and rotate
  on every refresh. Only SHA-256 token hashes are stored.
- IDs are strings in JSON; money/quantity values are decimal strings
  (quantity/cost 6 dp, amount/total 4 dp).
- Document types: `PURCHASE_RECEIPT`, `SALES_DELIVERY`, `OTHER_IN`,
  `OTHER_OUT`. Metadata is filtered by the caller's permissions and field
  policies; `HIDDEN` field-policy fields are removed from the metadata.
- M1 document endpoints accept `PURCHASE_RECEIPT` only. Product `sku_id` may
  be omitted (the default SKU is resolved) and `unit_id` may be omitted or set
  to a configured product conversion; `base_quantity` is derived from
  `ratio_to_base`.
- Purchase receipt numbers use `CG-YYYYMM-00001` from `sys_doc_sequence`
  inside the create transaction.
- Document responses include `updated_at` (RFC3339). Create/update/action
  responses re-read the persisted row inside the transaction, so `version` and
  totals are already the post-write values (no re-fetch needed).
- Approval posts inventory in the same transaction (moving weighted average,
  6-decimal rounding) and appends signed `inv_stock_ledger` rows linked to a
  new `inv_stock_posting` cycle. Unapprove and void of an approved receipt
  reverse only the latest unreversed cycle (same `posting_id`), mark
  `reversed_at`/`reversed_by`, and never touch earlier cycles. Reverse outbound
  that would make stock negative is rejected with `INSUFFICIENT_STOCK`.
- Warehouse/partner data scopes are enforced on lists and detail/actions.
  `policy.Project` masks `purchasing.purchase_receipt`, `masterdata.product`,
  `inventory.stock` and `inventory.ledger` fields for roles such as
  `warehouse`.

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
go test -race ./...
```

Covered without MySQL:

- `internal/core/policy` — HIDDEN/MASKED projection including nested structs,
  slices and nil pointers
- `internal/core/dec` — parsing, rounding, 6/4-decimal formatting
- `internal/core/authx` — Argon2id hash/verify and JWT issue/parse/expiry/type
- `internal/core/httpx` — error code/status mapping, error envelope, huma error
  hook conversion, pagination bounds
- `internal/app` — httptest coverage for `/healthz`, `/readyz`,
  `/api/v1/meta`, document-type list/get, auth requirement, 404 mapping and
  field-policy filtering (no database)
- `internal/modules/inventory` — moving-average inbound/outbound, zero
  balance, insufficient stock, rounding
- `internal/modules/purchasing` — state machine, line/unit-conversion math,
  purchase-receipt field projection

Integration test (real MySQL; skipped unless the DSN is set):

```bash
cd server
STOCKFORGE_TEST_DSN='stockforge:stockforge_dev@tcp(127.0.0.1:3307)/stockforge?parseTime=true&loc=UTC&charset=utf8mb4&time_zone=%27%2B00%3A00%27' \
  go test -race ./internal/modules/purchasing -run TestPurchaseReceiptLifecycle -v
```

It applies migrations, creates unique master data, creates/submits/approves a
receipt, asserts the balance and ledger, then runs two full approve/unapprove
cycles (asserting each cycle keeps its own posting id and earlier reversals are
not touched) and a final approve/void, before deleting its rows.

## Known M1 limitations / next steps

- Only `PURCHASE_RECEIPT` has a document workflow; the purchasing structure is
  reusable for other document types.
- Product update replaces the default SKU only; multi-SKU editing, batch/serial
  validation and price agreements are later work.
- Idempotency keys, rate limiting, refresh-token cleanup jobs and full
  `testcontainers-go` CI wiring are not implemented.
- `md_partner.enabled` is added by migration `00002`; the original `docs/03`
  DDL predates it.
