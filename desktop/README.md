# StockForge Desktop (M3-A)

Tauri 2 + Vue 3.5 + TypeScript + Vite 6 + Ant Design Vue 4 + Pinia + Vue Router.
M1/M2-A/M2-B/M2-C are wired end to end (master data, documents, finance and the
HTML → PDF print pipeline), M2-D adds the printing workspace, and M3-A adds the
BOM / work-order workspace with cost simulation, material issue, operation
reporting, completion receipts and shortage analysis. The BOM cost drawer also
shows a multi-level explosion, work orders accept a small logo image
(data URI, ≤1 MiB) for the laser step, and production issue/return/receipt
documents can be printed from the work-order drawer, appear as read-only tabs
in the shared document center. Any document type in the center can be
multi-selected for merged batch printing.

## Prerequisites

- Node.js 22+ and pnpm 10+
- Stable Rust 1.90+ (`rustup default stable`; current Tauri 2.12 MSRV)
- Tauri 2 platform prerequisites (WebView2, MSVC Build Tools on Windows;
  WebKitGTK/`libsecret` on Linux; Xcode tools on macOS)
- A reachable StockForge Go server for real login. The default base URL is
  `http://127.0.0.1:8080`.

Rust/Cargo is **not installed in the current authoring environment**. The Rust
sources are hand-reviewed but have not been compiled or `cargo fmt`/`clippy`ed
locally. Run the Rust checks below on a provisioned machine before trusting a
Tauri build.

## Commands

```bash
cd desktop
pnpm install
pnpm dev             # browser-only Vite server on 127.0.0.1:1420
pnpm typecheck       # vue-tsc --noEmit
pnpm build           # typecheck + Vite production build
pnpm test            # Vitest (money, document/finance/printing/manufacturing models, capabilities)
pnpm tauri dev       # full Tauri shell (requires Rust)
pnpm tauri build     # installers (requires Rust + platform tooling)
```

Useful environment variables:

```bash
# Browser fallback only; also editable on the login screen.
VITE_API_BASE_URL=http://127.0.0.1:8080 pnpm dev
```

The browser server needs CORS enabled by the Go server for `localhost:1420`.
Vite's `TAURI_DEV_HOST` is forwarded for LAN device testing.

## Browser fallback

`src/api/transport.ts` is the single HTTP boundary:

- Inside Tauri (detected via `__TAURI_INTERNALS__`), every API call goes through
  `invoke('api_request', ...)`; login/logout/status use `auth_*` commands.
- Outside Tauri it uses `fetch` against the configured base URL. This is a
  development convenience so the Vue app can be exercised without Rust.
- Refresh tokens from the browser fallback live in module memory only. Never
  persist them in `localStorage`/`sessionStorage`. Browser reload = logged out.
- In Tauri the refresh token is written to the OS keychain and the access token
  stays in Rust memory. Vue never receives the refresh token.

## Rust core

```text
src-tauri/src/
├── lib.rs              builder + command registration
├── state.rs            base URL, memory access token, reqwest client, refresh lock
├── http.rs             validated /api proxy, envelope/error mapping, GET retry
├── auth.rs             login / rotate / logout / status
├── keychain.rs         keyring read/write/delete (blocking work offloaded)
└── commands/
    ├── auth.rs         auth_login, auth_logout, auth_status, auth_refresh
    ├── api.rs          api_request(method, path, body, query, idempotencyKey)
    └── system.rs       system_info
```

Commands return `ClientError { code, message, traceId?, retryable, status?, details? }`.
The Rust HTTP layer accepts relative `/api/...` paths only; the WebView cannot
use it as an arbitrary URL fetch. `Idempotency-Key` is forwarded when supplied.

Tauri capabilities are minimal (`core:default` only). No shell plugin, broad
filesystem capability, or remote content navigation is enabled. CSP restricts
scripts/fonts to self and allows IPC. Ant Design Vue styles are injected, hence
the style-src exception.

## Contract TODOs (M1)

- Replace handwritten `src/api/types.ts` with types generated from
  `server/api/openapi.json` (`openapi-typescript` → `src/api/schema.d.ts`).
  Keep runtime metadata types handwritten because they are server-delivered.
- Login uses the server contract `{ login_name, password }` (UI still labels the
  field as 账号/username). Add `device_id`/`device_name` when device session
  management lands.
- Wire document create/update/submit/approve/void and server-side validation.
  Today `DocumentEditorPage.vue` renders header/line/custom fields from
  `document-type` metadata and shows placeholder actions.
- Add vxe-table virtual scrolling for large document lines and the full
  keyboard flow (Enter/Tab/F2/F4/Ctrl+S), product picker, and barcode input.
- Printing uses the server render endpoint (`pdf_base64`) and pdfjs-dist for
  preview; PDF download and the system print dialog work in the browser
  fallback. A dedicated Rust `print.rs` (temp file + OS print verb) is not
  implemented yet, so Tauri relies on the WebView/OS PDF handling.
- Regenerate the full OpenAPI-driven endpoint layer and add Playwright E2E for
  login, permission masking, document editing, and print preview.
- Updater is a config placeholder only. Add `tauri-plugin-updater`, a signed
  manifest endpoint, CI signing keys, and a public key in `tauri.conf.json`.
- Single-machine sidecar (docs/08 §9.6): bundle the Go server per target triple,
  start it from Tauri, health-check `127.0.0.1`, and configure MySQL in the
  installer. Not implemented in M0.
- Final brand icons. Placeholder icons were generated locally; replace before
  release.

## Icons

```bash
pnpm icons
```

The script writes valid PNG/ICO/ICNS assets to `src-tauri/icons`. Paths listed
in `tauri.conf.json` exist for Windows/macOS/Linux bundlers.

## Rust quality gates (on a machine with Rust)

```bash
cargo fmt --manifest-path desktop/src-tauri/Cargo.toml --check
cargo clippy --manifest-path desktop/src-tauri/Cargo.toml -- -D warnings
cargo test --manifest-path desktop/src-tauri/Cargo.toml
```

There are unit tests for URL normalization and API path validation. Input
validation happens at the IPC boundary; no token is logged or returned to the
WebView.
