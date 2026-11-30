package backup

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/apperr"
)

func TestBuildRestoreArgs(t *testing.T) {
	args, err := BuildRestoreArgs(&mysql.Config{
		User: "alice", Passwd: "s3cret", Net: "tcp", Addr: "db.internal:3307", DBName: "stockforge",
	})
	if err != nil {
		t.Fatalf("BuildRestoreArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--default-character-set=utf8mb4", "--host=db.internal", "--port=3307",
		"--user=alice", "--database=stockforge",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %v", want, args)
		}
	}
	if strings.Contains(joined, "s3cret") || strings.Contains(joined, "--databases") {
		t.Fatalf("unexpected restore args: %v", args)
	}

	unixArgs, err := BuildRestoreArgs(&mysql.Config{User: "a", Net: "unix", Addr: "/run/mysql.sock", DBName: "db"})
	if err != nil {
		t.Fatalf("unix args: %v", err)
	}
	unixJoined := strings.Join(unixArgs, " ")
	if !strings.Contains(unixJoined, "--socket=/run/mysql.sock") || strings.Contains(unixJoined, "--host=") {
		t.Fatalf("unix args = %v", unixArgs)
	}

	if _, err := BuildRestoreArgs(&mysql.Config{DBName: "  "}); !errors.Is(err, ErrDatabaseName) {
		t.Fatalf("empty db error = %v", err)
	}
	if _, err := BuildRestoreArgs(nil); err == nil {
		t.Fatal("nil config should be rejected")
	}
}

func TestResolveMysqlPathAndRestorerErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-mysql")
	if _, err := ResolveMysqlPath(missing); !errors.Is(err, ErrMysqlNotFound) {
		t.Fatalf("resolve missing = %v", err)
	}
	restorer := NewMySQLRestorer("u:p@tcp(127.0.0.1:3306)/?parseTime=true", "")
	if err := restorer.Restore(context.Background(), strings.NewReader("")); !errors.Is(err, ErrDatabaseName) {
		t.Fatalf("restore empty db = %v", err)
	}
}

func TestArchiveAndRunDTOs(t *testing.T) {
	verified := time.Date(2026, 1, 10, 13, 0, 0, 0, time.UTC)
	a := archiveDTO(Archive{
		ID: 42, TenantID: 1, Name: "stockforge-db-20260110-120000.zip", Kind: KindDB,
		SizeBytes: 10, CreatedAt: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
		LastVerifiedAt: &verified, Status: "COMPLETE",
	})
	if a.ID != "42" || a.Kind != "DB" || a.LastVerifiedAt == nil || a.Status != "COMPLETE" {
		t.Fatalf("archive dto = %+v", a)
	}
	finished := verified
	r := runDTO(Run{
		ID: 7, Kind: KindFiles, Trigger: TriggerSchedule, Status: RunSkipped,
		StartedAt: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC), FinishedAt: &finished,
		SkippedReason: "unchanged",
	})
	if r.ID != "7" || r.Status != "SKIPPED" || r.FinishedAt == "" || r.SkippedReason != "unchanged" {
		t.Fatalf("run dto = %+v", r)
	}
}

func TestMapBackupError(t *testing.T) {
	cases := []struct {
		err  error
		code apperr.Code
	}{
		{ErrPolicyInvalid, apperr.CodeValidation},
		{ErrRestoreConfirm, apperr.CodeValidation},
		{ErrAlreadyRunning, apperr.CodeConflict},
		{ErrInvalidName, apperr.CodeValidation},
		{ErrNotFound, apperr.CodeNotFound},
		{ErrArchiveInvalid, apperr.CodeValidation},
		{ErrChecksum, apperr.CodeValidation},
		{ErrRestoreTooLarge, apperr.CodeValidation},
		{ErrNotConfigured, apperr.CodeInternal},
		{ErrMysqldumpNotFound, apperr.CodeInternal},
		{ErrMysqlNotFound, apperr.CodeInternal},
		{errors.New("other"), apperr.CodeInternal},
	}
	for _, tc := range cases {
		mapped := mapBackupError(tc.err)
		var appErr *apperr.Error
		if !errors.As(mapped, &appErr) {
			t.Fatalf("%v did not map to apperr", tc.err)
		}
		if appErr.Code != tc.code {
			t.Errorf("%v mapped to %s, want %s", tc.err, appErr.Code, tc.code)
		}
		if appErr.MessageZh == "" {
			t.Errorf("%v missing Chinese message", tc.err)
		}
	}
}
