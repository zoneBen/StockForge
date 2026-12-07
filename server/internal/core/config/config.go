// Package config loads YAML configuration with STOCKFORGE_* environment
// overrides. Precedence: environment > YAML file > defaults (docs/08 §5.7).
package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gopkg.in/yaml.v3"
)

const envPrefix = "STOCKFORGE_"

// Config is the root configuration.
type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Discovery DiscoveryConfig `yaml:"discovery"`
	Database  DatabaseConfig  `yaml:"database"`
	Auth      AuthConfig      `yaml:"auth"`
	Log       LogConfig       `yaml:"log"`
	IDGen     IDGenConfig     `yaml:"idgen"`
	App       AppConfig       `yaml:"app"`
	Approval  ApprovalConfig  `yaml:"approval"`
	Print     PrintConfig     `yaml:"print"`
	Storage   StorageConfig   `yaml:"storage"`
	Backup    BackupConfig    `yaml:"backup"`
	License   LicenseConfig   `yaml:"license"`
}

// LicenseConfig controls the offline software license and client registry.
type LicenseConfig struct {
	// Enabled turns the license gate on. Disabling it is only intended for
	// local development and is loudly logged at startup.
	Enabled bool `yaml:"enabled"`
	// Dir stores license.sigil (0600).
	Dir string `yaml:"dir"`
	// Product is the signed product identifier accepted from .sigil files.
	Product string `yaml:"product"`
	// CorePath optionally overrides the embedded Sigil core wasm.
	CorePath string `yaml:"core_path"`
	// IssuerPublicKey is the trusted SM2 public key for the Go verifier. It
	// must match the key compiled into the core.
	IssuerPublicKey string `yaml:"issuer_public_key"`
	// CacheSeconds caches a successful verification.
	CacheSeconds int `yaml:"cache_seconds"`
	// ClientCacheSeconds caches approved-client lookups.
	ClientCacheSeconds int `yaml:"client_cache_seconds"`
	// TrustProxyHeaders uses the first X-Forwarded-For hop for loopback and
	// single-machine checks. Only enable behind a trusted reverse proxy.
	TrustProxyHeaders bool `yaml:"trust_proxy_headers"`
}

// BackupConfig controls scheduled database and upload backups.
type BackupConfig struct {
	// Enabled turns the scheduler on. Manual "run now" is still available.
	Enabled bool `yaml:"enabled"`
	// Dir holds the generated stockforge-backup-*.zip archives.
	Dir string `yaml:"dir"`
	// IntervalHours is the delay between scheduled runs.
	IntervalHours int `yaml:"interval_hours"`
	// RetentionDays deletes matching archives older than this after a run.
	RetentionDays int `yaml:"retention_days"`
	// MysqldumpPath overrides auto-detection of the mysqldump binary.
	MysqldumpPath string `yaml:"mysqldump_path"`
	// MysqlPath overrides auto-detection of the mysql client used by restore.
	MysqlPath string `yaml:"mysql_path"`
	// RestoreMaxMB caps restore archive uploads (default 2048 MiB).
	RestoreMaxMB int `yaml:"restore_max_mb"`
}

// StorageConfig controls the tenant-scoped upload directory.
type StorageConfig struct {
	// Dir is the root directory for uploaded product media and attachments.
	Dir string `yaml:"dir"`
	// MaxUploadMB is the largest accepted request body for POST /api/v1/files.
	MaxUploadMB int `yaml:"max_upload_mb"`
}

// ApprovalConfig controls amount-based approval gates.
type ApprovalConfig struct {
	// HighValueThreshold is a decimal string. "0" disables the gate; when set,
	// documents at or above it require approval.high_value.approve.
	HighValueThreshold string `yaml:"high_value_threshold"`
}

// DiscoveryConfig controls the LAN UDP responder used by desktop/mobile
// clients to auto-fill the server address. Manual entry still works for WAN.
type DiscoveryConfig struct {
	Enabled bool   `yaml:"enabled"`
	Port    int    `yaml:"port"`
	Name    string `yaml:"name"`
}

// ServerConfig controls the HTTP listener.
type ServerConfig struct {
	Bind                   string   `yaml:"bind"`
	PublicURL              string   `yaml:"public_url"`
	AllowedOrigins         []string `yaml:"allowed_origins"`
	ReadTimeoutSeconds     int      `yaml:"read_timeout_seconds"`
	WriteTimeoutSeconds    int      `yaml:"write_timeout_seconds"`
	IdleTimeoutSeconds     int      `yaml:"idle_timeout_seconds"`
	ShutdownTimeoutSeconds int      `yaml:"shutdown_timeout_seconds"`
}

// DatabaseConfig controls the MySQL pool. DSN must include parseTime=true and
// loc=UTC.
type DatabaseConfig struct {
	DSN             string `yaml:"dsn"`
	MaxOpen         int    `yaml:"max_open"`
	MaxIdle         int    `yaml:"max_idle"`
	ConnMaxLifetime string `yaml:"conn_max_lifetime"`
}

// AuthConfig controls JWT and password token lifetimes.
type AuthConfig struct {
	JWTSecret        string `yaml:"jwt_secret"`
	Issuer           string `yaml:"issuer"`
	AccessTTLMinutes int    `yaml:"access_ttl_minutes"`
	RefreshTTLDays   int    `yaml:"refresh_ttl_days"`
}

// LogConfig controls slog output.
type LogConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

// IDGenConfig configures the Snowflake node.
type IDGenConfig struct {
	Node int64 `yaml:"node"`
}

// AppConfig carries version metadata exposed by GET /api/v1/meta.
type AppConfig struct {
	ServerVersion     string            `yaml:"server_version"`
	MinClientVersions map[string]string `yaml:"min_client_versions"`
}

// PrintConfig controls HTML -> PDF rendering with headless Chrome/Edge
// (docs/08 §8). An empty BrowserPath means auto-detect common install paths.
type PrintConfig struct {
	BrowserPath    string `yaml:"browser_path"`
	CacheDir       string `yaml:"cache_dir"`
	ArchiveDir     string `yaml:"archive_dir"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
	Enabled        bool   `yaml:"enabled"`
	// Server-side print dispatch (mobile enqueues, server prints).
	SpoolDir        string   `yaml:"spool_dir"`
	DispatchEnabled bool     `yaml:"dispatch_enabled"`
	DispatchCommand []string `yaml:"dispatch_command"`
	PollSeconds     int      `yaml:"poll_seconds"`
	RetentionDays   int      `yaml:"retention_days"`
}

// Default returns the built-in defaults.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Bind:                   "127.0.0.1:8080",
			AllowedOrigins:         []string{},
			ReadTimeoutSeconds:     30,
			WriteTimeoutSeconds:    60,
			IdleTimeoutSeconds:     120,
			ShutdownTimeoutSeconds: 15,
		},
		Discovery: DiscoveryConfig{
			Enabled: true,
			Port:    47777,
		},
		Database: DatabaseConfig{
			MaxOpen:         20,
			MaxIdle:         5,
			ConnMaxLifetime: "30m",
		},
		Auth: AuthConfig{
			Issuer:           "stockforge",
			AccessTTLMinutes: 30,
			RefreshTTLDays:   14,
		},
		Log:      LogConfig{Level: "info", Format: "json"},
		IDGen:    IDGenConfig{Node: 1},
		Approval: ApprovalConfig{HighValueThreshold: "0"},
		App: AppConfig{
			ServerVersion:     "0.1.0",
			MinClientVersions: map[string]string{"desktop": "0.1.0", "mobile": "0.1.0"},
		},
		Print: PrintConfig{
			CacheDir:        "./data/pdf-cache",
			ArchiveDir:      "./data/print-archive",
			TimeoutSeconds:  15,
			Enabled:         true,
			SpoolDir:        "./data/print-spool",
			DispatchEnabled: true,
			PollSeconds:     5,
			RetentionDays:   30,
		},
		Storage: StorageConfig{
			Dir:         "./data/files",
			MaxUploadMB: 300,
		},
		Backup: BackupConfig{
			Enabled:       true,
			Dir:           "./data/backups",
			IntervalHours: 24,
			RetentionDays: 30,
		},
		License: LicenseConfig{
			Enabled:            true,
			Dir:                "./data/license",
			Product:            "stockforge",
			CacheSeconds:       60,
			ClientCacheSeconds: 15,
		},
	}
}

// Load reads path (YAML) if non-empty, applies env overrides and returns the
// result. A missing explicit path is an error; an empty path uses defaults.
func Load(path string) (*Config, error) {
	cfg := Default()
	if strings.TrimSpace(path) != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}
	applyEnv(cfg)
	return cfg, nil
}

// ValidateForOpenAPI checks only settings needed to build the API/spec. No DB
// or secret is required, so --dump-openapi works in a clean environment.
func (c *Config) ValidateForOpenAPI() error {
	if strings.TrimSpace(c.Server.Bind) == "" {
		return errors.New("server.bind must not be empty")
	}
	if c.IDGen.Node < 0 || c.IDGen.Node > 1023 {
		return fmt.Errorf("idgen.node must be between 0 and 1023, got %d", c.IDGen.Node)
	}
	return nil
}

// ValidateForServer checks everything a running server needs.
func (c *Config) ValidateForServer() error {
	if err := c.ValidateForOpenAPI(); err != nil {
		return err
	}
	if strings.TrimSpace(c.Database.DSN) == "" {
		return errors.New("database.dsn is required (set STOCKFORGE_DATABASE_DSN)")
	}
	if !strings.Contains(c.Database.DSN, "parseTime=true") {
		return errors.New("database.dsn must contain parseTime=true")
	}
	if c.Database.MaxOpen <= 0 {
		return errors.New("database.max_open must be > 0")
	}
	if c.Database.MaxIdle < 0 || c.Database.MaxIdle > c.Database.MaxOpen {
		return errors.New("database.max_idle must be between 0 and max_open")
	}
	if _, err := c.Database.ConnMaxLifetimeDuration(); err != nil {
		return err
	}
	if len(c.Auth.JWTSecret) < 32 {
		return errors.New("auth.jwt_secret must be at least 32 characters (set STOCKFORGE_AUTH_JWT_SECRET)")
	}
	if c.Auth.AccessTTLMinutes <= 0 || c.Auth.RefreshTTLDays <= 0 {
		return errors.New("auth token TTLs must be > 0")
	}
	if !c.HighValueThresholdIsValid() {
		return errors.New("approval.high_value_threshold must be a non-negative decimal")
	}
	if c.Discovery.Enabled {
		if c.Discovery.Port < 1 || c.Discovery.Port > 65535 {
			return fmt.Errorf("discovery.port must be between 1 and 65535, got %d", c.Discovery.Port)
		}
		if len(c.Discovery.Name) > 64 {
			return errors.New("discovery.name must be at most 64 characters")
		}
	}
	if strings.TrimSpace(c.Storage.Dir) == "" {
		c.Storage.Dir = "./data/files"
	}
	if c.Storage.MaxUploadMB <= 0 {
		return errors.New("storage.max_upload_mb must be > 0")
	}
	if strings.TrimSpace(c.Backup.Dir) == "" {
		c.Backup.Dir = "./data/backups"
	}
	if c.Backup.IntervalHours <= 0 {
		return errors.New("backup.interval_hours must be > 0")
	}
	if c.Backup.RetentionDays <= 0 {
		return errors.New("backup.retention_days must be > 0")
	}
	if c.Print.Enabled {
		if c.Print.TimeoutSeconds <= 0 {
			return errors.New("print.timeout_seconds must be > 0")
		}
		if strings.TrimSpace(c.Print.SpoolDir) == "" {
			c.Print.SpoolDir = "./data/print-spool"
		}
		if c.Print.PollSeconds <= 0 {
			c.Print.PollSeconds = 5
		}
		if c.Print.RetentionDays <= 0 {
			c.Print.RetentionDays = 30
		}
		if strings.TrimSpace(c.Print.CacheDir) == "" {
			return errors.New("print.cache_dir must not be empty")
		}
		if strings.TrimSpace(c.Print.ArchiveDir) == "" {
			c.Print.ArchiveDir = "./data/print-archive"
		}
	}
	if c.License.Enabled {
		if strings.TrimSpace(c.License.Dir) == "" {
			c.License.Dir = "./data/license"
		}
		if strings.TrimSpace(c.License.Product) == "" {
			c.License.Product = "stockforge"
		}
		if c.License.CacheSeconds <= 0 {
			c.License.CacheSeconds = 60
		}
		if c.License.ClientCacheSeconds <= 0 {
			c.License.ClientCacheSeconds = 15
		}
		if key := strings.TrimSpace(c.License.IssuerPublicKey); key != "" {
			decoded, err := hex.DecodeString(key)
			if err != nil || len(decoded) != 65 || decoded[0] != 0x04 {
				return errors.New("license.issuer_public_key must be a 65-byte SEC1 uncompressed key hex")
			}
		}
	}
	return nil
}

// ConnMaxLifetimeDuration parses database.conn_max_lifetime.
func (c *DatabaseConfig) ConnMaxLifetimeDuration() (time.Duration, error) {
	raw := strings.TrimSpace(c.ConnMaxLifetime)
	if raw == "" {
		return 30 * time.Minute, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("database.conn_max_lifetime: %w", err)
	}
	if d <= 0 {
		return 0, errors.New("database.conn_max_lifetime must be > 0")
	}
	return d, nil
}

// AccessTTL returns the access-token lifetime.
func (c *AuthConfig) AccessTTL() time.Duration {
	return time.Duration(c.AccessTTLMinutes) * time.Minute
}

// RefreshTTL returns the refresh-token lifetime.
func (c *AuthConfig) RefreshTTL() time.Duration {
	return time.Duration(c.RefreshTTLDays) * 24 * time.Hour
}

// applyEnv applies STOCKFORGE_* overrides. Only documented variables are read.
func applyEnv(cfg *Config) {
	setString(&cfg.Server.Bind, "SERVER_BIND")
	setString(&cfg.Server.PublicURL, "SERVER_PUBLIC_URL")
	setCSV(&cfg.Server.AllowedOrigins, "SERVER_ALLOWED_ORIGINS")
	setInt(&cfg.Server.ReadTimeoutSeconds, "SERVER_READ_TIMEOUT_SECONDS")
	setInt(&cfg.Server.WriteTimeoutSeconds, "SERVER_WRITE_TIMEOUT_SECONDS")
	setInt(&cfg.Server.IdleTimeoutSeconds, "SERVER_IDLE_TIMEOUT_SECONDS")
	setInt(&cfg.Server.ShutdownTimeoutSeconds, "SERVER_SHUTDOWN_TIMEOUT_SECONDS")

	setBool(&cfg.Discovery.Enabled, "DISCOVERY_ENABLED")
	setInt(&cfg.Discovery.Port, "DISCOVERY_PORT")
	setString(&cfg.Discovery.Name, "DISCOVERY_NAME")

	setString(&cfg.Database.DSN, "DATABASE_DSN")
	setInt(&cfg.Database.MaxOpen, "DATABASE_MAX_OPEN")
	setInt(&cfg.Database.MaxIdle, "DATABASE_MAX_IDLE")
	setString(&cfg.Database.ConnMaxLifetime, "DATABASE_CONN_MAX_LIFETIME")

	setString(&cfg.Auth.JWTSecret, "AUTH_JWT_SECRET")
	setString(&cfg.Auth.Issuer, "AUTH_ISSUER")
	setInt(&cfg.Auth.AccessTTLMinutes, "AUTH_ACCESS_TTL_MINUTES")
	setInt(&cfg.Auth.RefreshTTLDays, "AUTH_REFRESH_TTL_DAYS")

	setString(&cfg.Log.Level, "LOG_LEVEL")
	setString(&cfg.Log.Format, "LOG_FORMAT")

	setInt64(&cfg.IDGen.Node, "IDGEN_NODE")

	setString(&cfg.App.ServerVersion, "APP_SERVER_VERSION")
	setStringMap(&cfg.App.MinClientVersions, "APP_MIN_CLIENT_DESKTOP", "desktop")
	setStringMap(&cfg.App.MinClientVersions, "APP_MIN_CLIENT_MOBILE", "mobile")
	setString(&cfg.Approval.HighValueThreshold, "APPROVAL_HIGH_VALUE_THRESHOLD")

	setString(&cfg.Print.BrowserPath, "PRINT_BROWSER_PATH")
	setString(&cfg.Print.CacheDir, "PRINT_CACHE_DIR")
	setString(&cfg.Print.ArchiveDir, "PRINT_ARCHIVE_DIR")
	setInt(&cfg.Print.TimeoutSeconds, "PRINT_TIMEOUT_SECONDS")
	setBool(&cfg.Print.Enabled, "PRINT_ENABLED")
	setString(&cfg.Print.SpoolDir, "PRINT_SPOOL_DIR")
	setBool(&cfg.Print.DispatchEnabled, "PRINT_DISPATCH_ENABLED")
	setCSV(&cfg.Print.DispatchCommand, "PRINT_DISPATCH_COMMAND")
	setInt(&cfg.Print.PollSeconds, "PRINT_POLL_SECONDS")
	setInt(&cfg.Print.RetentionDays, "PRINT_RETENTION_DAYS")

	setString(&cfg.Storage.Dir, "STORAGE_DIR")
	setInt(&cfg.Storage.MaxUploadMB, "STORAGE_MAX_UPLOAD_MB")

	setBool(&cfg.Backup.Enabled, "BACKUP_ENABLED")
	setString(&cfg.Backup.Dir, "BACKUP_DIR")
	setInt(&cfg.Backup.IntervalHours, "BACKUP_INTERVAL_HOURS")
	setInt(&cfg.Backup.RetentionDays, "BACKUP_RETENTION_DAYS")
	setString(&cfg.Backup.MysqldumpPath, "BACKUP_MYSQLDUMP_PATH")
	setString(&cfg.Backup.MysqlPath, "BACKUP_MYSQL_PATH")
	setInt(&cfg.Backup.RestoreMaxMB, "BACKUP_RESTORE_MAX_MB")

	setBool(&cfg.License.Enabled, "LICENSE_ENABLED")
	setString(&cfg.License.Dir, "LICENSE_DIR")
	setString(&cfg.License.Product, "LICENSE_PRODUCT")
	setString(&cfg.License.CorePath, "LICENSE_CORE_PATH")
	setString(&cfg.License.IssuerPublicKey, "LICENSE_ISSUER_PUBLIC_KEY")
	setInt(&cfg.License.CacheSeconds, "LICENSE_CACHE_SECONDS")
	setInt(&cfg.License.ClientCacheSeconds, "LICENSE_CLIENT_CACHE_SECONDS")
	setBool(&cfg.License.TrustProxyHeaders, "LICENSE_TRUST_PROXY_HEADERS")
}

func env(key string) (string, bool) {
	v, ok := os.LookupEnv(envPrefix + key)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(v), true
}

func setString(dst *string, key string) {
	if v, ok := env(key); ok && v != "" {
		*dst = v
	}
}

func setInt(dst *int, key string) {
	v, ok := env(key)
	if !ok || v == "" {
		return
	}
	n, err := strconv.Atoi(v)
	if err == nil {
		*dst = n
	}
}

func setBool(dst *bool, key string) {
	v, ok := env(key)
	if !ok || v == "" {
		return
	}
	b, err := strconv.ParseBool(v)
	if err == nil {
		*dst = b
	}
}

func setInt64(dst *int64, key string) {
	v, ok := env(key)
	if !ok || v == "" {
		return
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err == nil {
		*dst = n
	}
}

func setCSV(dst *[]string, key string) {
	v, ok := env(key)
	if !ok || v == "" {
		return
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	*dst = out
}

func setStringMap(dst *map[string]string, key, mapKey string) {
	v, ok := env(key)
	if !ok || v == "" {
		return
	}
	if *dst == nil {
		*dst = map[string]string{}
	}
	(*dst)[mapKey] = v
}

// HighValueThresholdIsValid reports whether the configured threshold parses
// and is non-negative.
func (c *Config) HighValueThresholdIsValid() bool {
	raw := strings.TrimSpace(c.Approval.HighValueThreshold)
	if raw == "" {
		return true
	}
	d, err := decimal.NewFromString(raw)
	return err == nil && !d.IsNegative()
}
