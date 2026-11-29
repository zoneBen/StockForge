package config

import "testing"

func TestBackupDefaultsAndEnvOverrides(t *testing.T) {
	cfg := Default()
	if !cfg.Backup.Enabled || cfg.Backup.Dir != "./data/backups" ||
		cfg.Backup.IntervalHours != 24 || cfg.Backup.RetentionDays != 30 ||
		cfg.Backup.MysqldumpPath != "" {
		t.Fatalf("unexpected backup defaults: %+v", cfg.Backup)
	}

	t.Setenv("STOCKFORGE_BACKUP_ENABLED", "false")
	t.Setenv("STOCKFORGE_BACKUP_DIR", `D:\stockforge-backups`)
	t.Setenv("STOCKFORGE_BACKUP_INTERVAL_HOURS", "6")
	t.Setenv("STOCKFORGE_BACKUP_RETENTION_DAYS", "7")
	t.Setenv("STOCKFORGE_BACKUP_MYSQLDUMP_PATH", `C:\mysql\bin\mysqldump.exe`)

	loaded, err := Load("")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Backup.Enabled ||
		loaded.Backup.Dir != `D:\stockforge-backups` ||
		loaded.Backup.IntervalHours != 6 ||
		loaded.Backup.RetentionDays != 7 ||
		loaded.Backup.MysqldumpPath != `C:\mysql\bin\mysqldump.exe` {
		t.Fatalf("backup env overrides not applied: %+v", loaded.Backup)
	}

	loaded.Database.DSN = "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true&loc=UTC"
	loaded.Auth.JWTSecret = "0123456789abcdef0123456789abcdef"
	if err := loaded.ValidateForServer(); err != nil {
		t.Fatalf("backup config should validate: %v", err)
	}

	loaded.Backup.IntervalHours = 0
	if err := loaded.ValidateForServer(); err == nil {
		t.Fatal("expected zero backup.interval_hours to be rejected")
	}
}
