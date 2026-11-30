// Package backup creates scheduled archives of the database and uploaded
// documents. DB archives and files archives are independent: each has its own
// policy, schedule, archive name and retention.
//
// Database-only archives contain database.sql and manifest.json. Files-only
// archives contain files/... and a manifest with per-file checksums. Legacy
// combined archives (stockforge-backup-*.zip) stay readable and restorable.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
)

const (
	backupNamePrefix = "stockforge-backup-"
	backupNameSuffix = ".zip"
	backupTimeLayout = "20060102-150405"

	dbNamePrefix    = "stockforge-db-"
	filesNamePrefix = "stockforge-files-"

	// DefaultRestoreMaxBytes caps an uploaded restore archive (2 GiB).
	DefaultRestoreMaxBytes int64 = 2 << 30
)

var (
	backupNamePattern = regexp.MustCompile(`^stockforge-(db|files|backup)-(\d{8}-\d{6})\.zip$`)

	// ErrAlreadyRunning means another backup or restore is still in progress.
	ErrAlreadyRunning = errors.New("backup: a backup is already running")
	// ErrInvalidName means the requested archive name is not a backup name.
	ErrInvalidName = errors.New("backup: invalid backup name")
	// ErrNotFound means the requested archive does not exist.
	ErrNotFound = errors.New("backup: backup not found")
	// ErrNotConfigured means the persistence store was not wired.
	ErrNotConfigured = errors.New("backup: backup persistence is not configured")
	// ErrPolicyInvalid means a policy value failed validation.
	ErrPolicyInvalid = errors.New("backup: invalid policy")

	fallbackIDs atomic.Int64
)

// Options configures a Service.
type Options struct {
	Dir           string
	StorageDir    string
	DSN           string
	DatabaseName  string
	Interval      time.Duration
	Retention     time.Duration
	MysqldumpPath string
	MysqlPath     string
	Version       string
	Logger        *slog.Logger
	Enabled       bool
	// Dump overrides mysqldump; tests inject a fake.
	Dump DumpFunc
	// Restore overrides the mysql client; tests inject a fake.
	Restore RestoreFunc
	// Now overrides the clock; tests pin it for deterministic names.
	Now func() time.Time
	// Local is the server-local timezone used for DAILY/WEEKLY policies.
	Local *time.Location
	// Tick overrides the policy scheduler interval (default one minute).
	Tick time.Duration
	// RestoreMaxBytes caps restore uploads (default 2 GiB).
	RestoreMaxBytes int64

	// Store, when non-nil, overrides DB. Tests inject a fake store.
	Store Store
	// DB enables the policy scheduler and archive/run persistence.
	DB *sql.DB
	// IDs supplies snowflake ids for archive and run rows.
	IDs *idgen.Generator
	// Audit receives run success/failure and restore audit entries.
	Audit *audit.Writer
}

// Service creates, lists, prunes and restores backup archives.
type Service struct {
	dir        string
	storageDir string
	dbName     string
	interval   time.Duration
	retention  time.Duration
	version    string
	enabled    bool
	logger     *slog.Logger
	dump       DumpFunc
	restore    RestoreFunc
	now        func() time.Time
	local      *time.Location
	tick       time.Duration

	store      Store
	db         *sql.DB
	ids        *idgen.Generator
	audit      *audit.Writer
	restoreMax int64

	// runMu guards the legacy combined Run. It is kept for compatibility with
	// callers that still invoke Run directly.
	runMu sync.Mutex

	lockMu    sync.Mutex
	kindLocks map[Kind]*sync.Mutex

	ctxMu  sync.RWMutex
	runCtx context.Context

	restarterMu sync.RWMutex
	restarter   func()
}

// New validates options and builds the service. Directories are created
// lazily so a disabled or misconfigured backup section does not block startup.
func New(opts Options) (*Service, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		return nil, errors.New("backup: dir is required")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve backup dir: %w", err)
	}

	storageDir := strings.TrimSpace(opts.StorageDir)
	if storageDir != "" {
		absStorage, absErr := filepath.Abs(storageDir)
		if absErr != nil {
			return nil, fmt.Errorf("resolve storage dir: %w", absErr)
		}
		storageDir = absStorage
	}

	interval := opts.Interval
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	retention := opts.Retention
	if retention <= 0 {
		retention = 30 * 24 * time.Hour
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	local := opts.Local
	if local == nil {
		local = time.Local
	}
	tick := opts.Tick
	if tick <= 0 {
		tick = time.Minute
	}
	restoreMax := opts.RestoreMaxBytes
	if restoreMax <= 0 {
		restoreMax = DefaultRestoreMaxBytes
	}

	dbName := strings.TrimSpace(opts.DatabaseName)
	if dbName == "" && strings.TrimSpace(opts.DSN) != "" {
		if cfg, parseErr := mysql.ParseDSN(opts.DSN); parseErr == nil {
			dbName = strings.TrimSpace(cfg.DBName)
		}
	}

	dump := opts.Dump
	if dump == nil {
		dump = NewMySQLDumper(opts.DSN, opts.MysqldumpPath).Dump
	}
	restore := opts.Restore
	if restore == nil {
		restore = NewMySQLRestorer(opts.DSN, opts.MysqlPath).Restore
	}

	store := opts.Store
	if store == nil {
		store = NewSQLStore(opts.DB)
	}
	auditWriter := opts.Audit
	if auditWriter == nil && opts.IDs != nil {
		auditWriter = audit.New(opts.IDs, clock.Func(func() time.Time { return now() }))
	}

	return &Service{
		dir:        absDir,
		storageDir: storageDir,
		dbName:     dbName,
		interval:   interval,
		retention:  retention,
		version:    opts.Version,
		enabled:    opts.Enabled,
		logger:     logger,
		dump:       dump,
		restore:    restore,
		now:        now,
		local:      local,
		tick:       tick,
		store:      store,
		db:         opts.DB,
		ids:        opts.IDs,
		audit:      auditWriter,
		restoreMax: restoreMax,
		kindLocks: map[Kind]*sync.Mutex{
			KindDB:    {},
			KindFiles: {},
		},
	}, nil
}

// LogError records a failed run with the configured logger. Callers use it to
// keep the client-facing message generic.
func (s *Service) LogError(err error) {
	if err != nil {
		s.logger.Warn("backup run failed", "error", err)
	}
}

// MaxRestoreBytes reports the upload cap for restore-upload.
func (s *Service) MaxRestoreBytes() int64 { return s.restoreMax }

// SetRestarter installs the process restart hook invoked after a successful
// restore. Wiring lives in main.go; the backup module never restarts itself.
func (s *Service) SetRestarter(fn func()) {
	s.restarterMu.Lock()
	s.restarter = fn
	s.restarterMu.Unlock()
}

// BackgroundContext returns the service lifetime context so HTTP-triggered
// runs survive a client disconnect. Falls back to context.Background when the
// service was not started (tests, manual embedding).
func (s *Service) BackgroundContext() context.Context {
	s.ctxMu.RLock()
	ctx := s.runCtx
	s.ctxMu.RUnlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func (s *Service) setRunContext(ctx context.Context) {
	s.ctxMu.Lock()
	s.runCtx = ctx
	s.ctxMu.Unlock()
}

// Start enables the scheduler. With a store it uses the 1-minute policy
// ticker; without one it keeps the legacy fixed-interval loop so embedding
// tests and pre-migration deployments still work.
func (s *Service) Start(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.setRunContext(ctx)
	// Seed defaults even when scheduling is disabled so the settings page and
	// manual runs see policies from the first request.
	if s.store != nil {
		if err := s.seedPolicies(ctx); err != nil {
			s.logger.Warn("seed backup policies failed", "error", err)
		}
	}
	if !s.enabled {
		return
	}
	if s.store == nil {
		go s.runLoop(ctx)
		return
	}
	go s.policyLoop(ctx)
}

func (s *Service) runLoop(ctx context.Context) {
	s.runScheduled(ctx)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runScheduled(ctx)
		}
	}
}

func (s *Service) runScheduled(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	info, err := s.Run(ctx)
	if err != nil {
		if errors.Is(err, ErrAlreadyRunning) {
			s.logger.Warn("scheduled backup skipped: previous run still active")
			return
		}
		if ctx.Err() == nil {
			s.logger.Warn("scheduled backup failed", "error", err)
		}
		return
	}
	s.logger.Info("scheduled backup complete",
		"name", info.Name, "size_bytes", info.SizeBytes)
}

// --- policy scheduler -------------------------------------------------------

func (s *Service) policyLoop(ctx context.Context) {
	s.evaluatePolicies(ctx)

	ticker := time.NewTicker(s.tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.evaluatePolicies(ctx)
		}
	}
}

// DefaultPolicies derives the initial policies from config.
func (s *Service) DefaultPolicies() []Policy {
	intervalHours := int(s.interval / time.Hour)
	if intervalHours < 1 {
		intervalHours = 24
	}
	retentionDays := int(s.retention / (24 * time.Hour))
	if retentionDays < 1 {
		retentionDays = 30
	}
	return []Policy{
		{Kind: KindDB, Enabled: s.enabled, Schedule: ScheduleDaily, IntervalHours: intervalHours, AtTime: DefaultAtTime, Weekday: 1, RetentionDays: retentionDays},
		{Kind: KindFiles, Enabled: s.enabled, Schedule: ScheduleDaily, IntervalHours: intervalHours, AtTime: DefaultAtTime, Weekday: 1, RetentionDays: retentionDays},
	}
}

func (s *Service) seedPolicies(ctx context.Context) error {
	if s.store == nil {
		return nil
	}
	return s.store.SeedPolicies(ctx, s.DefaultPolicies())
}

func (s *Service) evaluatePolicies(ctx context.Context) {
	if s.store == nil || ctx.Err() != nil {
		return
	}
	tenants, err := s.store.TenantIDs(ctx)
	if err != nil {
		s.logger.Warn("backup scheduler: list tenants failed", "error", err)
		return
	}
	now := s.now()
	for _, tenantID := range tenants {
		policies, err := s.store.ListPolicies(ctx, tenantID)
		if err != nil {
			s.logger.Warn("backup scheduler: list policies failed", "tenant", tenantID, "error", err)
			continue
		}
		for _, p := range policies {
			if !p.Enabled || (p.Kind != KindDB && p.Kind != KindFiles) {
				continue
			}
			last, err := s.store.LastRun(ctx, tenantID, p.Kind)
			if err != nil {
				s.logger.Warn("backup scheduler: last run failed", "tenant", tenantID, "kind", p.Kind, "error", err)
				continue
			}
			var lastAt *time.Time
			if last != nil {
				lastAt = &last.StartedAt
			}
			if !PolicyDueAt(p, lastAt, now, s.local) {
				continue
			}
			if _, err := s.startRun(ctx, tenantID, p.Kind, TriggerSchedule,
				audit.Actor{TenantID: tenantID}, true); err != nil {
				if !errors.Is(err, ErrAlreadyRunning) {
					s.logger.Warn("backup scheduler: start failed",
						"tenant", tenantID, "kind", p.Kind, "error", err)
				}
				continue
			}
			s.logger.Info("scheduled backup started", "tenant", tenantID, "kind", p.Kind)
		}
	}
}

// --- run engine -------------------------------------------------------------

// Run creates one legacy combined archive. It is retained for compatibility
// with pre-upgrade callers and the no-store fallback scheduler.
func (s *Service) StartRunAsync(tenantID int64, kinds Kind, trigger Trigger, actor audit.Actor) ([]RunDTO, error) {
	if tenantID <= 0 {
		return nil, errors.New("backup: tenant is required")
	}
	if !trigger.valid() {
		return nil, fmt.Errorf("backup: invalid trigger %q", trigger)
	}
	planned, err := expandKinds(kinds)
	if err != nil {
		return nil, err
	}
	release, err := s.tryLockKinds(planned)
	if err != nil {
		return nil, err
	}
	runs := make([]*Run, 0, len(planned))
	now := s.now().UTC()
	for _, kind := range planned {
		run := &Run{
			ID:        s.nextID(),
			TenantID:  tenantID,
			Kind:      kind,
			Trigger:   trigger,
			Status:    RunRunning,
			StartedAt: now,
		}
		if s.store != nil {
			if err := s.store.InsertRun(context.Background(), run); err != nil {
				for _, started := range runs {
					s.finishRun(started, RunFailed, "", "", err.Error(), "")
				}
				release()
				return nil, err
			}
		}
		runs = append(runs, run)
	}
	go func() {
		defer release()
		for _, run := range runs {
			_ = s.executeRun(s.BackgroundContext(), run, actor)
		}
	}()
	out := make([]RunDTO, 0, len(runs))
	for _, run := range runs {
		out = append(out, runDTO(*run))
	}
	return out, nil
}

// RunNow executes DB and/or FILES runs synchronously for the legacy run-now
// endpoint. It still uses a detached context; callers pass BackgroundContext.
func (s *Service) RunNow(ctx context.Context, tenantID int64, kinds Kind, trigger Trigger, actor audit.Actor) ([]RunDTO, error) {
	planned, err := expandKinds(kinds)
	if err != nil {
		return nil, err
	}
	release, err := s.tryLockKinds(planned)
	if err != nil {
		return nil, err
	}
	defer release()
	if ctx == nil {
		ctx = context.Background()
	}
	var out []RunDTO
	var firstErr error
	now := s.now().UTC()
	for _, kind := range planned {
		run := &Run{
			ID:        s.nextID(),
			TenantID:  tenantID,
			Kind:      kind,
			Trigger:   trigger,
			Status:    RunRunning,
			StartedAt: now,
		}
		if s.store != nil {
			if err := s.store.InsertRun(ctx, run); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
		}
		if err := s.executeRun(ctx, run, actor); err != nil && firstErr == nil {
			firstErr = err
		}
		out = append(out, runDTO(*run))
	}
	return out, firstErr
}

func (s *Service) startRun(ctx context.Context, tenantID int64, kind Kind, trigger Trigger, actor audit.Actor, async bool) (*Run, error) {
	if kind != KindDB && kind != KindFiles {
		return nil, fmt.Errorf("backup: kind must be DB or FILES")
	}
	release, err := s.tryLockKinds([]Kind{kind})
	if err != nil {
		return nil, err
	}
	run := &Run{
		ID:        s.nextID(),
		TenantID:  tenantID,
		Kind:      kind,
		Trigger:   trigger,
		Status:    RunRunning,
		StartedAt: s.now().UTC(),
	}
	if s.store != nil {
		if err := s.store.InsertRun(ctx, run); err != nil {
			release()
			return nil, err
		}
	}
	if async {
		go func() {
			defer release()
			_ = s.executeRun(ctx, run, actor)
		}()
		return run, nil
	}
	err = s.executeRun(ctx, run, actor)
	release()
	return run, err
}

// executeRun assumes the process-level kind lock is held. It takes the DB-level
// named lock, performs the dump, records the run and prunes old archives.
func (s *Service) executeRun(ctx context.Context, run *Run, actor audit.Actor) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if s.store != nil {
		key := lockName(run.TenantID, run.Kind)
		release, acquired, err := s.store.AcquireLock(ctx, key)
		if err != nil {
			s.finishRun(run, RunFailed, "", "", err.Error(), "")
			return err
		}
		if !acquired {
			s.finishRun(run, RunSkipped, "", "", "", "上一次备份仍在进行中")
			return nil
		}
		defer release()
	}
	if err := ctx.Err(); err != nil {
		s.finishRun(run, RunFailed, "", "", "备份已取消", "")
		return err
	}

	var archive *Archive
	var skipReason string
	var err error
	switch run.Kind {
	case KindDB:
		archive, err = s.createDBArchive(ctx, run.TenantID, run.Trigger)
	case KindFiles:
		archive, skipReason, err = s.createFilesArchive(ctx, run.TenantID, run.Trigger, false)
	default:
		err = fmt.Errorf("backup: unsupported run kind %q", run.Kind)
	}
	if err != nil {
		s.finishRun(run, RunFailed, "", "", err.Error(), "")
		s.auditRun(ctx, actor, run, false)
		return err
	}
	if skipReason != "" {
		s.finishRun(run, RunSkipped, "", "", "", skipReason)
		s.auditRun(ctx, actor, run, true)
		s.pruneArchives(ctx, run.TenantID, run.Kind)
		return nil
	}
	name := ""
	if archive != nil {
		name = archive.Name
	}
	s.finishRun(run, RunSuccess, name, "备份完成", "", "")
	s.auditRun(ctx, actor, run, true)
	s.pruneArchives(ctx, run.TenantID, run.Kind)
	return nil
}

func (s *Service) finishRun(run *Run, status RunStatus, archiveName, message, errorMessage, skippedReason string) {
	now := s.now().UTC()
	run.Status = status
	run.FinishedAt = &now
	run.ArchiveName = archiveName
	run.Message = message
	run.ErrorMessage = errorMessage
	run.SkippedReason = skippedReason
	if s.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.FinishRun(ctx, run); err != nil {
		s.logger.Warn("update backup run failed", "id", run.ID, "error", err)
	}
}

func (s *Service) auditRun(ctx context.Context, actor audit.Actor, run *Run, ok bool) {
	if s.audit == nil || s.db == nil {
		return
	}
	if actor.TenantID == 0 {
		actor.TenantID = run.TenantID
	}
	entry := audit.Entry{
		Action:     audit.ActionCreate,
		EntityType: "sys_backup_run",
		EntityID:   run.ID,
		After: map[string]any{
			"kind":           string(run.Kind),
			"trigger":        string(run.Trigger),
			"status":         string(run.Status),
			"archive_name":   run.ArchiveName,
			"skipped_reason": run.SkippedReason,
			"error":          run.ErrorMessage,
			"success":        ok,
		},
	}
	writeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.audit.Write(writeCtx, s.db, actor, entry); err != nil {
		s.logger.Warn("write backup audit failed", "run", run.ID, "error", err)
	}
}

func (s *Service) auditRestore(ctx context.Context, actor audit.Actor, tenantID int64, result *RestoreResult, err error) {
	if s.audit == nil || s.db == nil {
		return
	}
	if actor.TenantID == 0 {
		actor.TenantID = tenantID
	}
	status := "SUCCESS"
	var message any = result
	if err != nil {
		status = "FAILED"
		message = map[string]any{"archive": result.ArchiveName, "error": err.Error()}
	}
	writeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if writeErr := s.audit.Write(writeCtx, s.db, actor, audit.Entry{
		Action:     audit.ActionCreate,
		EntityType: "sys_backup_restore",
		EntityID:   tenantID,
		After:      map[string]any{"status": status, "result": message},
	}); writeErr != nil {
		s.logger.Warn("write restore audit failed", "error", writeErr)
	}
}

func expandKinds(kinds Kind) ([]Kind, error) {
	switch kinds {
	case "", KindBoth:
		return []Kind{KindDB, KindFiles}, nil
	case KindDB:
		return []Kind{KindDB}, nil
	case KindFiles:
		return []Kind{KindFiles}, nil
	default:
		return nil, fmt.Errorf("backup: kinds must be DB, FILES or BOTH")
	}
}

func (s *Service) kindLock(kind Kind) *sync.Mutex {
	s.lockMu.Lock()
	defer s.lockMu.Unlock()
	mu := s.kindLocks[kind]
	if mu == nil {
		mu = &sync.Mutex{}
		s.kindLocks[kind] = mu
	}
	return mu
}

func (s *Service) tryLockKinds(kinds []Kind) (func(), error) {
	seen := make(map[Kind]bool, len(kinds))
	var acquired []*sync.Mutex
	for _, kind := range kinds {
		if seen[kind] {
			continue
		}
		seen[kind] = true
		mu := s.kindLock(kind)
		if !mu.TryLock() {
			for i := len(acquired) - 1; i >= 0; i-- {
				acquired[i].Unlock()
			}
			return nil, ErrAlreadyRunning
		}
		acquired = append(acquired, mu)
	}
	return func() {
		for i := len(acquired) - 1; i >= 0; i-- {
			acquired[i].Unlock()
		}
	}, nil
}

func (s *Service) nextID() int64 {
	if s.ids != nil {
		return s.ids.Next()
	}
	for {
		id := time.Now().UnixNano() + fallbackIDs.Add(1)
		if id > 0 {
			return id
		}
	}
}

func lockName(tenantID int64, kind Kind) string {
	return "sf_backup_" + strconv.FormatInt(tenantID, 10) + "_" + string(kind)
}
