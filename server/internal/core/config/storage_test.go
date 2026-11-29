package config

import "testing"

func TestStorageDefaultsAndEnvOverrides(t *testing.T) {
	cfg := Default()
	if cfg.Storage.Dir != "./data/files" || cfg.Storage.MaxUploadMB != 300 {
		t.Fatalf("unexpected storage defaults: %+v", cfg.Storage)
	}

	t.Setenv("STOCKFORGE_STORAGE_DIR", `D:\stockforge-files`)
	t.Setenv("STOCKFORGE_STORAGE_MAX_UPLOAD_MB", "512")
	loaded, err := Load("")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Storage.Dir != `D:\stockforge-files` || loaded.Storage.MaxUploadMB != 512 {
		t.Fatalf("storage env overrides not applied: %+v", loaded.Storage)
	}

	loaded.Database.DSN = "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true&loc=UTC"
	loaded.Auth.JWTSecret = "0123456789abcdef0123456789abcdef"
	if err := loaded.ValidateForServer(); err != nil {
		t.Fatalf("storage config should validate: %v", err)
	}

	loaded.Storage.MaxUploadMB = 0
	if err := loaded.ValidateForServer(); err == nil {
		t.Fatal("expected zero storage.max_upload_mb to be rejected")
	}
}
