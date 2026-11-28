package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsAndOpenAPIValidation(t *testing.T) {
	cfg := Default()
	if cfg.Server.Bind == "" || cfg.Database.MaxOpen != 20 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if err := cfg.ValidateForOpenAPI(); err != nil {
		t.Fatalf("defaults should validate for openapi: %v", err)
	}
	if err := cfg.ValidateForServer(); err == nil {
		t.Fatal("server validation must reject a missing DSN")
	}
}

func TestYAMLAndEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	yaml := "server:\n  bind: 0.0.0.0:9999\ndatabase:\n  max_open: 7\n"
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("STOCKFORGE_SERVER_BIND", "127.0.0.1:7777")
	t.Setenv("STOCKFORGE_DATABASE_MAX_OPEN", "15")
	t.Setenv("STOCKFORGE_AUTH_ACCESS_TTL_MINUTES", "45")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Server.Bind != "127.0.0.1:7777" {
		t.Errorf("env must override yaml bind, got %q", cfg.Server.Bind)
	}
	if cfg.Database.MaxOpen != 15 {
		t.Errorf("env must override max_open, got %d", cfg.Database.MaxOpen)
	}
	if cfg.Auth.AccessTTLMinutes != 45 {
		t.Errorf("access ttl = %d", cfg.Auth.AccessTTLMinutes)
	}
}

func TestPrintDefaultsAndEnvOverrides(t *testing.T) {
	cfg := Default()
	if !cfg.Print.Enabled || cfg.Print.CacheDir != "./data/pdf-cache" || cfg.Print.TimeoutSeconds != 15 {
		t.Fatalf("unexpected print defaults: %+v", cfg.Print)
	}
	if cfg.Print.BrowserPath != "" {
		t.Fatalf("browser path should default to auto-detect, got %q", cfg.Print.BrowserPath)
	}

	t.Setenv("STOCKFORGE_PRINT_BROWSER_PATH", `C:\Program Files\Chrome\chrome.exe`)
	t.Setenv("STOCKFORGE_PRINT_CACHE_DIR", `D:\cache\pdf`)
	t.Setenv("STOCKFORGE_PRINT_TIMEOUT_SECONDS", "20")
	t.Setenv("STOCKFORGE_PRINT_ENABLED", "false")
	loaded, err := Load("")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Print.BrowserPath != `C:\Program Files\Chrome\chrome.exe` ||
		loaded.Print.CacheDir != `D:\cache\pdf` ||
		loaded.Print.TimeoutSeconds != 20 ||
		loaded.Print.Enabled {
		t.Fatalf("print env overrides not applied: %+v", loaded.Print)
	}

	loaded.Database.DSN = "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true&loc=UTC"
	loaded.Auth.JWTSecret = "0123456789abcdef0123456789abcdef"
	if err := loaded.ValidateForServer(); err != nil {
		t.Fatalf("disabled print config should not block startup: %v", err)
	}
}

func TestServerValidation(t *testing.T) {
	cfg := Default()
	cfg.Database.DSN = "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true&loc=UTC"
	cfg.Auth.JWTSecret = "0123456789abcdef0123456789abcdef"
	if err := cfg.ValidateForServer(); err != nil {
		t.Fatalf("expected valid config: %v", err)
	}

	cfg.Database.DSN = "user:pass@tcp(127.0.0.1:3306)/stockforge"
	if err := cfg.ValidateForServer(); err == nil {
		t.Fatal("expected parseTime validation error")
	}
}
