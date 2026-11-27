# StockForge Server (Go)

StockForge ERP server: chi + huma v2, MySQL 8, goose migrations, Argon2id +
JWT auth, the unified response envelope, data scopes, field masking and the
M1/M2-A/M2-B vertical slice: master data, purchase receipt/return, sales
order/delivery/return, transfer, stocktake, real inventory posting, finance
accounts, receipts/payments/fund transfers, AR/AP and aging. The structure
follows `docs/08` and `docs/09`.

> M1 implemented `masterdata`, `inventory` (posting + queries) and
> `purchasing` (PURCHASE_RECEIPT). M2-A extends the shared
> `biz_document` service to `SALES_ORDER`, `SALES_DELIVERY`, `SALES_RETURN`,
> `PURCHASE_RETURN`, `TRANSFER`, `STOCKTAKE_ENTRY`, `STOCKTAKE_ADJUST` (plus
> the metadata-only `OTHER_IN`/`OTHER_OUT`). M2-B adds the `finance` module:
> accounts, receipts, payments, fund transfers, allocation to AR/AP bills,
> account ledger and aging. Manufacturing and printing remain future
> milestones.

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
│   ├── modules/inventory/           posting (moving average, transfer, stocktake) + queries
│   ├── modules/purchasing/          shared document lifecycle for all M2-A doc types
│   ├── modules/finance/             accounts, receipts/payments/transfers, AR/AP, aging
│   ├── demo/                        idempotent demo seed (--seed-demo)
│   └── app/                        chi + huma wiring and middleware
├── db/
│   ├── migrations/                 embedded goose migrations (00001-00005)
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
  inventory view (no approve permission, and **no `finance.*` permission**)
- data scope `ALL` for `masterdata.product`, `masterdata.partner`,
  `masterdata.warehouse`, `inventory.stock`, `inventory.ledger` and each
  document policy resource; admin additionally gets `finance.payment`,
  `finance.account` and `finance.ar_ap` scopes
- for `warehouse`: field policies masking `purchase_price`, `retail_price`,
  `wholesale_price`, `min_price`, `avg_cost`, `stock_amount`, `unit_cost`,
  `unit_price`, `amount`, `total_amount`, `discount_amount`, `tax_amount`
  (`gross_profit` is hidden)

`--seed-demo` additionally creates (only when missing):

- units `个` / `张` / `片` / `箱`, category `金属制品`
- warehouse `MAIN` (`主仓`, default), supplier `SUP-001` (`示例供应商`)
- products `FIN-BM-001`, `RAW-METAL-001`, `RAW-BOX-001`, `RAW-MANUAL-001`
  with default SKUs and purchase/retail prices
- finance accounts `现金` (`CASH`) and `银行账户` (`BANK`), balance 0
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
- `00004_m2a_document_lines.sql` adds `fulfilled_quantity`,
  `returned_quantity` and `counted_quantity` to `biz_document_line`,
  `fulfillment_status` to `biz_document`, and source/status lookup indexes.
  Rollback is a documented compensating script (forward-only).
- `00005_m2b_finance_indexes.sql` adds finance/AR-AP lookup indexes on
  `fin_payment`, `fin_payment_allocation` and `biz_document`. It does not
  change column semantics; rollback is a documented compensating script.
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
| GET | `/api/v1/documents?doc_type=...&...` | `<resource>.view` of the doc type |
| POST | `/api/v1/documents` | `<resource>.create` of `doc_type` |
| GET, PUT | `/api/v1/documents/{id}` | `<resource>.view` / `.edit` |
| POST | `/api/v1/documents/{id}/submit` | `<resource>.edit` |
| POST | `/api/v1/documents/{id}/approve` | `<resource>.approve` |
| POST | `/api/v1/documents/{id}/unapprove` | `<resource>.approve` |
| POST | `/api/v1/documents/{id}/void` | `<resource>.void` |
| GET | `/api/v1/inventory/stock` | `inventory.stock.view` |
| GET | `/api/v1/inventory/ledger` | `inventory.ledger.view` |
| GET, POST | `/api/v1/accounts` | `finance.account.view` / `.create` |
| GET, PUT | `/api/v1/accounts/{id}` | `finance.account.view` / `.edit` |
| GET | `/api/v1/accounts/{id}/ledger` | `finance.account.view` |
| GET | `/api/v1/payments?payment_type=&...` | `finance.payment.view` |
| POST | `/api/v1/payments` | `finance.payment.create` (`finance.transfer.create` for `TRANSFER_FUND`) |
| GET, PUT | `/api/v1/payments/{id}` | `finance.payment.view` / `.edit` |
| POST | `/api/v1/payments/{id}/submit` | `finance.payment.edit` (compatibility no-op) |
| POST | `/api/v1/payments/{id}/approve` | `finance.payment.approve` (`finance.transfer.approve` for transfers) |
| POST | `/api/v1/payments/{id}/unapprove` | same as approve |
| POST | `/api/v1/payments/{id}/void` | `finance.payment.void` |
| GET | `/api/v1/ar-ap?type=AR\|AP&...` | `finance.ar_ap.view` |
| GET | `/api/v1/ar-ap/aging?type=AR\|AP&as_of=&partner_id=` | `finance.ar_ap.view` |

- Bearer access tokens live 30 minutes; refresh tokens live 14 days and rotate
  on every refresh. Only SHA-256 token hashes are stored.
- IDs are strings in JSON; money/quantity values are decimal strings
  (quantity/cost 6 dp, amount/total 4 dp).
- Document types and number prefixes: `PURCHASE_RECEIPT` (`CG`),
  `PURCHASE_RETURN` (`CGTH`), `SALES_ORDER` (`XS`), `SALES_DELIVERY` (`XSCK`),
  `SALES_RETURN` (`XSTH`), `TRANSFER` (`DB`), `STOCKTAKE_ENTRY` (`PD`),
  `STOCKTAKE_ADJUST` (`PDTZ`), plus metadata-only `OTHER_IN`/`OTHER_OUT`
  (`QTRK`/`QTCK`, now also served by the shared endpoints).
- One path serves every `doc_type`; the handler resolves the document type and
  enforces `<resource>.<action>` dynamically (`purchasing.purchase_receipt`,
  `purchasing.purchase_return`, `sales.sales_order`, `sales.sales_delivery`,
  `sales.sales_return`, `inventory.transfer`, `inventory.stocktake`,
  `inventory.other_in/out`). `doc_type` defaults to `PURCHASE_RECEIPT` when
  omitted (list/create).
- Product `sku_id` may be omitted (the default SKU is resolved) and `unit_id`
  may be omitted or set to a configured product conversion; `base_quantity` is
  derived from `ratio_to_base`. `source_doc_id` is optional and, when set,
  requires a `source_line_id` on every line.
- Source rules: `SALES_DELIVERY` may reference an approved `SALES_ORDER`,
  `SALES_RETURN` an approved `SALES_DELIVERY`, `PURCHASE_RETURN` an approved
  `PURCHASE_RECEIPT`. Quantities are validated in base units against
  `quantity - fulfilled/returned` both at draft creation and again under a row
  lock at approval. Delivery approval updates the order line
  `fulfilled_quantity` and the order `fulfillment_status`
  (`NONE`/`PARTIAL`/`COMPLETE`); returns update `returned_quantity`.
- AR/AP: `SALES_DELIVERY` and (since M2-B) `PURCHASE_RECEIPT` set
  `debt_amount = +total_amount`; `SALES_RETURN` and `PURCHASE_RETURN` set a
  negative `debt_amount`; orders keep zero. Unapprove/void of a bill is
  rejected while an approved finance payment still allocates against it.
- Return costs come from the original ledger snapshot (`SALES_RETURN` uses the
  delivery outbound cost; `PURCHASE_RETURN` the receipt inbound cost). When no
  source/ledger row exists, the current moving average is used and the action
  response carries `warnings`.
- `TRANSFER` writes both legs in one transaction: outbound from the header
  warehouse at the current average, inbound to each line's
  `target_warehouse_id` at the same cost. `STOCKTAKE_ADJUST` compares each
  counted (base) quantity with the locked on-hand balance and posts gains at
  the current average / losses at the current average, rejecting negative
  stock. `STOCKTAKE_ENTRY` records counts only.
- Approval posts inventory in the same transaction (moving weighted average,
  6-decimal rounding) and appends signed `inv_stock_ledger` rows linked to a
  new `inv_stock_posting` cycle. Unapprove and void of an approved document
  reverse only the latest unreversed cycle (same `posting_id`), mark
  `reversed_at`/`reversed_by`, and never touch earlier cycles. Mixed-direction
  cycles (transfer/stocktake) are reversed by grouping ledger rows by
  direction, so both legs reverse. Reverse outbound that would make stock
  negative is rejected with `INSUFFICIENT_STOCK`.
- Warehouse/partner data scopes and field policies are applied to every new
  doc type. `policy.Project` masks unit prices/amounts/costs/debt for roles
  such as `warehouse` on `purchasing.purchase_receipt`,
  `purchasing.purchase_return`, `sales.sales_order`, `sales.sales_delivery`,
  `sales.sales_return`, `inventory.transfer`, `inventory.stocktake`,
  `inventory.other_in/out`, `masterdata.product`, `inventory.stock` and
  `inventory.ledger`.

### Finance (M2-B)

- Payments use `fin_payment.payment_type` = `RECEIPT` / `PAYMENT` /
  `TRANSFER_FUND`, numbers `SK-YYYYMM-00001`, `FK-...`, `ZZ-...`. Status is
  `DRAFT -> APPROVED -> DRAFT` (unapprove) or `-> VOID`; approve/unapprove/void
  are single transactions and `submit` is a compatibility no-op.
- `balance` starts at `initial_amount` on account create and then changes only
  through approved receipts/payments/transfers. `initial_amount` is immutable
  on update. Account rows are locked in ascending id order (transfers lock both
  sides) to avoid deadlocks.
- `debt_amount` is the **open** receivable/payable and `paid_amount` is the
  cumulative allocated amount (`total_amount = paid + debt` for positive
  bills). Allocations reduce `debt_amount` and increase `paid_amount`; a bill
  cannot be over-allocated, and the unallocated remainder of a receipt/payment
  is allowed as an advance/prepayment. AR/AP open debt is `debt_amount`.
- Receipts credit the account and require a `CUSTOMER`/`BOTH` partner; payments
  debit it and require a `SUPPLIER`/`BOTH` partner, rejecting insufficient
  balance (there is no negative-balance config). Transfers move money between
  two accounts and take no partner/allocations. Reversals (unapprove/void) may
  drive a balance negative so an approved document can always be undone.
- Finance data scopes: `finance.payment` (partner), `finance.account`
  (account ids), `finance.ar_ap` (partner). Field policies apply to
  `finance.account` (`initial_amount`, `balance`), `finance.payment`
  (`amount`, allocation amounts) and `finance.ar_ap` (`total_amount`,
  `paid_amount`, `open_debt`, aging buckets).
- Aging uses `doc_date` buckets `0-30 / 31-60 / 61-90 / 90+` (30/60/90 belong
  to the lower bucket), only positive open debt, `as_of` defaults to today.
  Negative bills (returns/credits) appear in AR/AP totals but are not aged.
- The account ledger lists approved payments touching the account, including
  both transfer legs; it does not show the opening `initial_amount` row.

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
  balance, insufficient stock, rounding, stocktake difference, mixed-direction
  reversal grouping
- `internal/modules/purchasing` — state machine per type, quantity validation,
  source-quantity rules, order fulfillment computation, doc-type
  prefixes/permissions, purchase-receipt field projection
- `internal/modules/finance` — allocation totals/bill open-debt validation,
  payment state machine (double approve/void = 409 `INVALID_STATE`), aging
  bucket boundaries (30/60/90), amount/account-type validation, input
  normalization, and field projection for accounts/payments/AR-AP

Integration tests (real MySQL; skipped unless the DSN is set):

```bash
cd server
export STOCKFORGE_TEST_DSN='stockforge:stockforge_dev@tcp(127.0.0.1:3307)/stockforge?parseTime=true&loc=UTC&charset=utf8mb4&time_zone=%27%2B00%3A00%27'
go test -race ./internal/modules/purchasing -run 'TestPurchaseReceiptLifecycle|TestM2DocumentLifecycle' -v
go test -race ./internal/modules/finance -run TestFinanceLifecycle -v
go test -race ./internal/app -run TestWarehouseMetadataAndChineseSearchIntegration -v
```

`TestM2DocumentLifecycle` applies migrations, creates unique master data and
runs: purchase receipt 20 @ 10 -> sales order 10 -> delivery 4 (partial) ->
over-delivery rejection -> delivery 6 (complete) -> delivery unapprove/
re-approve -> sales return 2 at original cost -> over-return rejection ->
purchase return 2 at original cost -> transfer 3 with mixed-direction
unapprove/void -> stocktake gain/loss with double-approve rejection ->
stocktake entry (no stock effect) -> list filtering. It deletes its rows.

`TestFinanceLifecycle` creates a purchase receipt (AP 100) and sales delivery
(AR 100), then exercises account opening balances, receipt 60 with a 40
allocation, over-allocation rejection, double-approve rejection, bill
unapprove protection, receipt unapprove/void reversals, payment 30 with a 20
allocation, transfer between accounts, insufficient-balance rejection, AR/AP
lists/totals, aging, partner/account data scopes, account ledger and audit
rows. It also asserts the seeded warehouse role has zero `finance.*`
permissions.

## Known M2-A/M2-B limitations / next steps

- No `COMPLETED` status transition for orders: fulfillment is tracked in
  `fulfillment_status`, the order stays `APPROVED`.
- Sales orders do not reserve stock (docs/03 §10.3); deliveries are validated
  against the order quantity only, not current stock at draft time.
- Source links are one-directional and cannot be edited after submission;
  changing a delivery/return requires unapprove + edit.
- Returns with a source require the source document to still be `APPROVED`;
  no partial-return documents across multiple sources.
- `OTHER_IN`/`OTHER_OUT` are served by the shared endpoints but have no
  dedicated reason/cost UX in the metadata beyond `unit_price`.
- Product update replaces the default SKU only; multi-SKU editing, batch/serial
  validation and price agreements are later work.
- Idempotency keys, rate limiting, refresh-token cleanup jobs and full
  `testcontainers-go` CI wiring are not implemented.
- `md_partner.enabled` is added by migration `00002`; the original `docs/03`
  DDL predates it.
- Finance M2-B has no negative-balance configuration: payments/transfers with
  insufficient balance are always rejected, while unapprove/void reversals are
  allowed to go negative.
- Bill unapprove/void is blocked while an approved finance allocation exists,
  but there is no automatic reversal of finance documents when a bill is
  voided directly in the database.
- Aging does not net negative bills (returns/credits) into positive buckets;
  AR/AP totals include them. The ledger omits the opening `initial_amount`
  row and has no running balance.
- Multi-currency, exchange gains/losses, fees, invoices/tax reporting,
  reconciliation statements, prepayment application and bank import are out
  of M2-B scope.
