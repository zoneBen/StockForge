// Command stockforge-server runs the StockForge API server.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"stockforge/server/internal/app"
	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/config"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/discovery"
	"stockforge/server/internal/core/filestore"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/core/logging"
	"stockforge/server/internal/core/restart"
	"stockforge/server/internal/demo"
	"stockforge/server/internal/meta"
	"stockforge/server/internal/modules/backup"
	"stockforge/server/internal/modules/company"
	"stockforge/server/internal/modules/dashboard"
	"stockforge/server/internal/modules/files"
	"stockforge/server/internal/modules/finance"
	"stockforge/server/internal/modules/identity"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/license"
	licenseassets "stockforge/server/internal/modules/license/assets"
	"stockforge/server/internal/modules/manufacturing"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/notify"
	"stockforge/server/internal/modules/printing"
	"stockforge/server/internal/modules/printjobs"
	"stockforge/server/internal/modules/purchasing"

	"github.com/shopspring/decimal"
)

// Set by GoReleaser via -ldflags.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "stockforge-server: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("stockforge-server", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", "", "path to YAML config (env overrides still apply)")
	dumpOpenAPI := fs.Bool("dump-openapi", false, "write api/openapi.json and exit (no database required)")
	migrateOnly := fs.Bool("migrate-only", false, "run embedded migrations and exit")
	seedDemo := fs.Bool("seed-demo", false, "seed demo master data and a warehouse user before starting")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if version != "" && version != "dev" {
		cfg.App.ServerVersion = version
	}

	if *dumpOpenAPI {
		if err := cfg.ValidateForOpenAPI(); err != nil {
			return err
		}
		logger := logging.New(cfg.Log.Level, cfg.Log.Format)
		a := app.Build(app.Options{
			Config:            cfg,
			Logger:            logger,
			ServerVersion:     cfg.App.ServerVersion,
			MinClientVersions: cfg.App.MinClientVersions,
		})
		data, err := a.OpenAPIJSON()
		if err != nil {
			return fmt.Errorf("render openapi: %w", err)
		}
		out := filepath.Join("api", "openapi.json")
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fmt.Errorf("create api dir: %w", err)
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", out, err)
		}
		fmt.Fprintf(os.Stderr, "wrote %s (%d bytes)\n", out, len(data))
		return nil
	}

	if err := cfg.ValidateForServer(); err != nil {
		return err
	}
	logger := logging.New(cfg.Log.Level, cfg.Log.Format)
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(rootCtx, cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := database.Migrate(rootCtx, db); err != nil {
		return err
	}
	if *migrateOnly {
		logger.Info("migrations complete")
		return nil
	}

	ids, err := idgen.New(cfg.IDGen.Node)
	if err != nil {
		return fmt.Errorf("init id generator: %w", err)
	}
	if err := identity.Seed(rootCtx, db, ids, logger); err != nil {
		return err
	}
	if err := masterdata.SeedUnits(rootCtx, db, ids, identity.TenantID, logger); err != nil {
		return err
	}
	if *seedDemo {
		if err := demo.Run(rootCtx, db, ids, logger); err != nil {
			return err
		}
	}

	licenseService, closeLicense, err := initLicense(rootCtx, cfg, db, ids, logger)
	if err != nil {
		return err
	}
	defer closeLicense()

	jwt, err := authx.NewJWTManager(authx.JWTConfig{
		Secret:     cfg.Auth.JWTSecret,
		Issuer:     cfg.Auth.Issuer,
		AccessTTL:  cfg.Auth.AccessTTL(),
		RefreshTTL: cfg.Auth.RefreshTTL(),
	})
	if err != nil {
		return fmt.Errorf("init jwt manager: %w", err)
	}

	diskStore, err := filestore.New(cfg.Storage.Dir, clock.System{})
	if err != nil {
		return fmt.Errorf("init filestore: %w", err)
	}
	fileTokens, err := files.NewTokenSigner(cfg.Auth.JWTSecret, files.DefaultTokenTTL)
	if err != nil {
		return fmt.Errorf("init file token signer: %w", err)
	}
	fileService := files.NewService(files.NewStore(db, ids, clock.System{}, diskStore, fileTokens))
	logger.Info("file store ready", "dir", diskStore.Root(), "max_upload_mb", cfg.Storage.MaxUploadMB)

	store := identity.NewStore(db, ids, clock.System{})
	identityService := identity.NewService(store, jwt, clock.System{}, identity.Settings{
		ServerVersion:     cfg.App.ServerVersion,
		MinClientVersions: cfg.App.MinClientVersions,
		PermissionVersion: meta.CatalogVersion,
	})

	masterDataService := masterdata.NewService(masterdata.NewStore(db, ids, clock.System{}))
	masterDataService.SetFileURLSigner(func(tenantID, fileID int64) (string, string) {
		return fileService.SignFileURL(tenantID, fileID)
	})
	companyService := company.NewService(company.NewStore(db, ids, clock.System{}))
	inventoryStore := inventory.NewStore(db)
	inventoryPosting := inventory.NewPostingService(db, ids, clock.System{})
	inventoryService := inventory.NewService(inventoryStore)
	inventoryService.SetDocumentAccess(func(caps *authx.Capabilities, docType string, _ int64) bool {
		if caps == nil {
			return false
		}
		if manufacturing.IsProductionDocType(docType) {
			return caps.Has(manufacturing.PermWOView)
		}
		code, ok := purchasing.PermissionFor(docType, "view")
		return ok && caps.Has(code)
	})
	purchasingService := purchasing.NewService(
		purchasing.NewStore(db, ids, clock.System{}),
		masterDataService,
		inventoryPosting,
		clock.System{},
	)
	purchasingService.SetUserDirectory(identityService)
	if raw := cfg.Approval.HighValueThreshold; raw != "" {
		if threshold, err := decimal.NewFromString(raw); err == nil {
			purchasingService.SetHighValueThreshold(threshold)
		}
	}
	financeService := finance.NewService(
		finance.NewStore(db, ids, clock.System{}),
		masterDataService,
		clock.System{},
	)
	financeService.SetFileURLSigner(func(tenantID, fileID int64) (string, string) {
		return fileService.SignFileURL(tenantID, fileID)
	})
	purchasingService.SetRetailFinance(financeService)
	manufacturingService := manufacturing.NewService(
		manufacturing.NewStore(db, ids, clock.System{}),
		masterDataService,
		purchasingService,
		inventoryPosting,
		clock.System{},
	)
	manufacturingService.SetAudit(audit.New(ids, clock.System{}))

	if err := printing.Seed(rootCtx, db, ids, logger); err != nil {
		return err
	}
	printRenderer := printing.NewChromeRenderer(printing.RendererConfig{
		BrowserPath: cfg.Print.BrowserPath,
		CacheDir:    cfg.Print.CacheDir,
		Timeout:     time.Duration(cfg.Print.TimeoutSeconds) * time.Second,
		Enabled:     cfg.Print.Enabled,
	}, logger)
	if printRenderer.Available() {
		logger.Info("pdf renderer ready", "browser", printRenderer.BrowserPath(), "cache_dir", cfg.Print.CacheDir)
	} else {
		logger.Warn("pdf renderer unavailable; printing will return 503",
			"enabled", cfg.Print.Enabled, "browser_path", cfg.Print.BrowserPath)
	}
	printingService := printing.NewService(
		printing.NewStore(db, ids, clock.System{}),
		purchasingService,
		masterDataService,
		printRenderer,
		clock.System{},
		logger,
	)
	printingService.SetProductionDocuments(manufacturingService)
	printingService.SetPaymentDocuments(financeService)
	printingService.SetSealLoader(func(ctx context.Context, tenantID, fileID int64) ([]byte, error) {
		data, _, err := fileService.ReadFile(ctx, tenantID, fileID)
		return data, err
	})
	printingService.SetStatementLoader(func(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*printing.StatementPrintData, error) {
		if caps == nil || !caps.Has("finance.ar_ap.view") {
			return nil, apperr.Forbidden("missing permission: finance.ar_ap.view")
		}
		detail, err := financeService.GetPartnerStatement(ctx, tenantID, caps, id)
		if err != nil {
			return nil, err
		}
		return statementPrintData(detail)
	})
	printingService.SetArchiveDir(cfg.Print.ArchiveDir)
	if cfg.Print.ArchiveDir != "" {
		logger.Info("print archive enabled", "archive_dir", cfg.Print.ArchiveDir)
	}

	printerLister := printjobs.NewSystemPrinterLister(logger)

	var printDispatcher printjobs.Dispatcher
	if cfg.Print.DispatchEnabled {
		dispatcher, err := printjobs.NewDispatcher(cfg.Print.DispatchCommand, printerLister, logger)
		if err != nil {
			return fmt.Errorf("init print dispatcher: %w", err)
		}
		printDispatcher = dispatcher
	}
	printJobService := printjobs.NewService(
		printjobs.NewStore(db, ids, clock.System{}),
		printingService,
		printDispatcher,
		cfg.Print.SpoolDir,
		time.Duration(cfg.Print.PollSeconds)*time.Second,
		time.Duration(cfg.Print.RetentionDays)*24*time.Hour,
		cfg.Print.DispatchEnabled,
		clock.System{},
		logger,
	)
	printJobService.SetPrinterLister(printerLister)
	printJobService.Start(rootCtx)

	backupService, err := backup.New(backup.Options{
		Dir:           cfg.Backup.Dir,
		StorageDir:    cfg.Storage.Dir,
		DSN:           cfg.Database.DSN,
		Interval:      time.Duration(cfg.Backup.IntervalHours) * time.Hour,
		Retention:     time.Duration(cfg.Backup.RetentionDays) * 24 * time.Hour,
		MysqldumpPath: cfg.Backup.MysqldumpPath,
		MysqlPath:     cfg.Backup.MysqlPath,
		RestoreMaxBytes: func() int64 {
			if cfg.Backup.RestoreMaxMB > 0 {
				return int64(cfg.Backup.RestoreMaxMB) << 20
			}
			return 0
		}(),
		Version: cfg.App.ServerVersion,
		Logger:  logger,
		Enabled: cfg.Backup.Enabled,
		DB:      db,
		IDs:     ids,
	})
	if err != nil {
		return fmt.Errorf("init backup service: %w", err)
	}
	backupService.SetRestarter(restart.Self)
	backupService.Start(rootCtx)

	notifyService := notify.New(notify.Options{
		DB:             db,
		IDs:            ids,
		Now:            clock.System{},
		Logger:         logger,
		JWTSecret:      cfg.Auth.JWTSecret,
		AllowedOrigins: cfg.Server.AllowedOrigins,
		PollInterval:   2 * time.Second,
		TicketTTL:      60 * time.Second,
	})
	notifyService.Start(rootCtx)

	a := app.Build(app.Options{
		Config:            cfg,
		Logger:            logger,
		DB:                db,
		JWT:               jwt,
		CapabilityLoader:  identityService,
		Identity:          identityService,
		Company:           companyService,
		Dashboard:         dashboard.NewService(dashboard.NewStore(db)),
		MasterData:        masterDataService,
		Inventory:         inventoryService,
		Purchasing:        purchasingService,
		Finance:           financeService,
		Manufacturing:     manufacturingService,
		Printing:          printingService,
		PrintJobs:         printJobService,
		Files:             fileService,
		Backup:            backupService,
		Notify:            notifyService,
		License:           licenseService,
		ServerVersion:     cfg.App.ServerVersion,
		MinClientVersions: cfg.App.MinClientVersions,
	})

	if cfg.Discovery.Enabled {
		if len(discovery.CandidateURLs(cfg.Server.PublicURL, cfg.Server.Bind, nil)) == 0 {
			logger.Warn("lan discovery enabled but no reachable URL",
				"bind", cfg.Server.Bind,
				"hint", "bind 0.0.0.0:8080 or set server.public_url")
		} else {
			responder, err := discovery.New(discovery.Config{
				Enabled:   true,
				Port:      cfg.Discovery.Port,
				Name:      cfg.Discovery.Name,
				PublicURL: cfg.Server.PublicURL,
				Bind:      cfg.Server.Bind,
				Version:   cfg.App.ServerVersion,
			}, logger)
			if err != nil {
				return fmt.Errorf("init lan discovery: %w", err)
			}
			defer func() { _ = responder.Close() }()
			go func() {
				if err := <-responder.Start(rootCtx); err != nil {
					logger.Warn("lan discovery stopped", "error", err)
				}
			}()
		}
	}

	srv := &http.Server{
		Addr:         cfg.Server.Bind,
		Handler:      a.Handler(),
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeoutSeconds) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeoutSeconds) * time.Second,
		IdleTimeout:  time.Duration(cfg.Server.IdleTimeoutSeconds) * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening", "bind", cfg.Server.Bind)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-rootCtx.Done():
		logger.Info("shutdown requested")
	}

	shutdownTimeout := time.Duration(cfg.Server.ShutdownTimeoutSeconds) * time.Second
	if shutdownTimeout <= 0 {
		shutdownTimeout = 15 * time.Second
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	logger.Info("server stopped")
	return nil
}

func initLicense(ctx context.Context, cfg *config.Config, db *sql.DB, ids *idgen.Generator, logger *slog.Logger) (*license.Service, func(), error) {
	if !cfg.License.Enabled {
		logger.Warn("software license gate is disabled; business endpoints are open, license management UI stays available")
	}

	coreBytes := licenseassets.CoreWasm
	coreSM3 := licenseassets.CoreSM3
	if path := strings.TrimSpace(cfg.License.CorePath); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, fmt.Errorf("read license core %s: %w", path, err)
		}
		coreBytes = data
		coreSM3 = ""
		logger.Warn("using external sigil core; hash is not pinned", "path", path)
	}

	var verifier license.Verifier
	corePinned := false
	closer := func() {}
	wasmVerifier, err := license.NewWasmVerifier(ctx, coreBytes, coreSM3)
	if err != nil {
		logger.Warn("sigil wasm core unavailable; using Go verifier", "error", err)
		publicKey := strings.TrimSpace(cfg.License.IssuerPublicKey)
		if publicKey == "" {
			publicKey = licenseassets.DefaultIssuerPublicKey
		}
		goVerifier, goErr := license.NewGoVerifier(publicKey)
		if goErr != nil {
			return nil, nil, fmt.Errorf("init license verifier: %w", goErr)
		}
		verifier = goVerifier
	} else {
		verifier = wasmVerifier
		corePinned = coreSM3 != ""
		closer = func() { wasmVerifier.Close(context.Background()) }
	}
	if configured := strings.TrimSpace(cfg.License.IssuerPublicKey); configured != "" && !strings.EqualFold(configured, licenseassets.DefaultIssuerPublicKey) {
		logger.Warn("configured issuer key differs from the embedded core key; the wasm core still trusts its embedded key",
			"issuer_public_key", configured)
	}

	registry := license.NewRegistry(db, ids, clock.System{}, logger)
	svc, err := license.New(license.Options{
		Dir:               cfg.License.Dir,
		Product:           cfg.License.Product,
		TenantID:          identity.TenantID,
		Verifier:          verifier,
		Registry:          registry,
		Now:               clock.System{},
		Logger:            logger,
		CacheTTL:          time.Duration(cfg.License.CacheSeconds) * time.Second,
		ClientCacheTTL:    time.Duration(cfg.License.ClientCacheSeconds) * time.Second,
		TrustProxyHeaders: cfg.License.TrustProxyHeaders,
		CorePinned:        corePinned,
		DisableGate:       !cfg.License.Enabled,
	})
	if err != nil {
		closer()
		return nil, nil, fmt.Errorf("init license service: %w", err)
	}
	status := svc.Status(ctx)
	logger.Info("license gate ready",
		"state", status.State,
		"edition", status.Edition,
		"machine_code", status.MachineCode)
	return svc, closer, nil
}

// statementPrintData converts the finance statement detail into the printing
// module's loader contract. String ids are parsed because finance DTOs expose
// ids as strings on the wire.
func statementPrintData(d *finance.PartnerStatementDetailDTO) (*printing.StatementPrintData, error) {
	if d == nil {
		return nil, apperr.NotFound("partner statement not found")
	}
	id, err := strconv.ParseInt(strings.TrimSpace(d.ID), 10, 64)
	if err != nil || id <= 0 {
		return nil, apperr.Internal("invalid partner statement id")
	}
	partnerID, _ := strconv.ParseInt(strings.TrimSpace(d.Partner.ID), 10, 64)
	lines := make([]printing.StatementPrintLine, 0, len(d.Lines))
	for _, line := range d.Lines {
		lines = append(lines, printing.StatementPrintLine{
			Date: line.Date, DocNo: line.DocNo, Type: line.Type,
			Summary: line.Summary, Increase: line.Increase,
			Decrease: line.Decrease, Balance: line.Balance,
		})
	}
	return &printing.StatementPrintData{
		ID:             id,
		Period:         d.Period,
		PeriodStart:    d.PeriodStart,
		PeriodEnd:      d.PeriodEnd,
		PartnerID:      partnerID,
		PartnerCode:    d.Partner.Code,
		PartnerName:    d.Partner.Name,
		PartnerType:    d.Partner.PartnerType,
		OpeningBalance: d.OpeningBalance,
		IncreaseTotal:  d.IncreaseTotal,
		DecreaseTotal:  d.DecreaseTotal,
		ClosingBalance: d.ClosingBalance,
		LineCount:      d.LineCount,
		Status:         d.Status,
		GeneratedAt:    d.GeneratedAt,
		Lines:          lines,
	}, nil
}
