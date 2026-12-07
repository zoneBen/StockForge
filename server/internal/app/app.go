// Package app wires chi, huma, middleware and module routes.
package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/config"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/logging"
	"stockforge/server/internal/core/maintenance"
	"stockforge/server/internal/core/policy"
	"stockforge/server/internal/meta"
	"stockforge/server/internal/modules/backup"
	"stockforge/server/internal/modules/company"
	"stockforge/server/internal/modules/dashboard"
	"stockforge/server/internal/modules/files"
	"stockforge/server/internal/modules/finance"
	"stockforge/server/internal/modules/identity"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/license"
	"stockforge/server/internal/modules/manufacturing"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/notify"
	"stockforge/server/internal/modules/printing"
	"stockforge/server/internal/modules/printjobs"
	"stockforge/server/internal/modules/purchasing"
)

// Options are the dependencies needed to build the HTTP app.
type Options struct {
	Config            *config.Config
	Logger            *slog.Logger
	DB                *sql.DB
	JWT               *authx.JWTManager
	CapabilityLoader  authx.CapabilityLoader
	Identity          *identity.Service
	Company           *company.Service
	Dashboard         *dashboard.Service
	MasterData        *masterdata.Service
	Inventory         *inventory.Service
	Purchasing        *purchasing.Service
	Finance           *finance.Service
	Manufacturing     *manufacturing.Service
	Printing          *printing.Service
	PrintJobs         *printjobs.Service
	Files             *files.Service
	Backup            *backup.Service
	Notify            *notify.Service
	License           *license.Service
	ServerVersion     string
	MinClientVersions map[string]string
}

// App holds the router and huma API.
type App struct {
	router chi.Router
	api    huma.API
	logger *slog.Logger
	db     *sql.DB
}

// Build constructs the HTTP application. It works without a database so
// --dump-openapi and handler tests can run in a clean environment.
func Build(opts Options) *App {
	cfg := opts.Config
	if cfg == nil {
		cfg = config.Default()
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	version := opts.ServerVersion
	if version == "" {
		version = cfg.App.ServerVersion
	}
	minVersions := opts.MinClientVersions
	if minVersions == nil {
		minVersions = cfg.App.MinClientVersions
	}

	httpx.InstallHumaErrorHook()

	router := chi.NewRouter()
	uploadLimit := uploadRequestLimit(cfg)
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				limit := int64(defaultRequestBodyLimit)
				// Only multipart uploads receive the larger body budget; every
				// other endpoint keeps the 4 MiB ceiling.
				if r.Method == http.MethodPost && r.URL.Path == "/api/v1/files" {
					limit = uploadLimit
				}
				if r.Method == http.MethodPost && r.URL.Path == "/api/v1/system/backups/restore-upload" {
					limit = 2<<30 + 1<<20
					if opts.Backup != nil {
						limit = opts.Backup.MaxRestoreBytes() + 1<<20
					}
				}
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	})
	router.Use(Recover(logger))
	router.Use(Trace)
	router.Use(maintenance.Middleware)
	router.Use(AccessLog(logger))
	router.Use(CORS(cfg.Server.AllowedOrigins))
	// Client registration and the license gate run before authentication so a
	// revoked or unapproved installation never reaches credential handling.
	if opts.License != nil {
		router.Use(opts.License.Middleware)
	}
	if opts.JWT != nil && opts.CapabilityLoader != nil {
		auth := authx.NewAuthenticator(opts.JWT, opts.CapabilityLoader, logger)
		router.Use(auth.Middleware)
	}
	router.Use(newPrintRateLimiter(30, time.Minute).middleware)

	hcfg := huma.DefaultConfig("StockForge API", version)
	hcfg.Info.Description = "StockForge ERP server API (M1 vertical slice). All responses use the {data,meta} or {error} envelope."
	// Huma's default schema-link transformer rewrites structs by reflection and
	// would bypass apperr.Error.MarshalJSON, breaking the {error:{...}} envelope.
	// Keep the wire format authoritative and drop the $schema/Link decoration.
	hcfg.CreateHooks = nil
	hcfg.Transformers = nil
	hcfg.OpenAPIPath = ""
	hcfg.DocsPath = ""
	hcfg.SchemasPath = ""
	hcfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearerAuth": {
			Type:         "http",
			Scheme:       "bearer",
			BearerFormat: "JWT",
			Description:  "Access token from POST /api/v1/auth/login",
		},
	}
	api := humachi.New(router, hcfg)
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.NotFound("route not found"))
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.New(apperr.CodeValidation, "method not allowed").WithStatus(http.StatusMethodNotAllowed))
	})

	meta.Register(api, meta.Deps{
		ServerVersion:     version,
		MinClientVersions: minVersions,
		Projector:         policy.New(),
	})
	identity.Register(api, opts.Identity)
	company.Register(api, opts.Company)
	dashboard.Register(api, opts.Dashboard)
	masterdata.Register(api, opts.MasterData)
	files.Register(api, opts.Files)
	inventory.Register(api, opts.Inventory)
	purchasing.Register(api, opts.Purchasing)
	finance.Register(api, opts.Finance)
	manufacturing.Register(api, opts.Manufacturing)
	printing.Register(api, opts.Printing)
	printjobs.Register(api, opts.PrintJobs)
	backup.Register(api, opts.Backup)
	notify.Register(api, opts.Notify)
	notify.MountRaw(router, opts.Notify)
	license.Register(api, opts.License)

	a := &App{router: router, api: api, logger: logger, db: opts.DB}
	router.Get("/healthz", a.healthz)
	router.Get("/readyz", a.readyz)
	return a
}

const (
	defaultRequestBodyLimit int64 = 4 << 20
	uploadOverheadBytes     int64 = 1 << 20
	defaultMaxUploadMB            = 300
)

// uploadRequestLimit returns the request body budget for multipart uploads:
// storage.max_upload_mb plus room for the multipart envelope.
func uploadRequestLimit(cfg *config.Config) int64 {
	mb := defaultMaxUploadMB
	if cfg != nil && cfg.Storage.MaxUploadMB > 0 {
		mb = cfg.Storage.MaxUploadMB
	}
	return int64(mb)<<20 + uploadOverheadBytes
}

// Handler returns the root http.Handler.
func (a *App) Handler() http.Handler { return a.router }

// API exposes the huma API.
func (a *App) API() huma.API { return a.api }

// OpenAPIDocument returns the OpenAPI document.
func (a *App) OpenAPIDocument() *huma.OpenAPI { return a.api.OpenAPI() }

// OpenAPIJSON renders the committed OpenAPI snapshot.
func (a *App) OpenAPIJSON() ([]byte, error) {
	b, err := json.MarshalIndent(a.api.OpenAPI(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

type healthPayload struct {
	Status   string `json:"status"`
	Database string `json:"database,omitempty"`
}

func (a *App) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, httpx.Envelope[healthPayload]{
		Data: healthPayload{Status: "ok"},
		Meta: httpx.NewMeta(logging.TraceIDFromContext(r.Context())),
	})
}

func (a *App) readyz(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	payload := healthPayload{Status: "ok", Database: "ok"}
	if a.db == nil {
		if a.logger != nil {
			a.logger.Warn("readyz without database configured",
				slog.String("trace_id", logging.TraceIDFromContext(ctx)))
		}
		writeJSON(w, http.StatusOK, httpx.Envelope[healthPayload]{
			Data: healthPayload{Status: "ok", Database: "not_configured"},
			Meta: httpx.NewMeta(logging.TraceIDFromContext(ctx)),
		})
		return
	}
	if err := pingDB(ctx, a.db); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, httpx.Envelope[healthPayload]{
		Data: payload,
		Meta: httpx.NewMeta(logging.TraceIDFromContext(ctx)),
	})
}

func pingDB(ctx context.Context, db *sql.DB) error {
	return database.Health(ctx, db)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
