package backup

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestBuildDumpArgs(t *testing.T) {
	cfg := &mysql.Config{
		User:   "alice",
		Passwd: "s3cret",
		Net:    "tcp",
		Addr:   "db.internal:3307",
		DBName: "stockforge",
	}
	args, err := BuildDumpArgs(cfg)
	if err != nil {
		t.Fatalf("BuildDumpArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--single-transaction",
		"--quick",
		"--routines",
		"--triggers",
		"--default-character-set=utf8mb4",
		"--host=db.internal",
		"--port=3307",
		"--user=alice",
		"--databases",
		"stockforge",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %v", want, args)
		}
	}
	if strings.Contains(joined, "s3cret") {
		t.Fatalf("password must never appear in argv: %v", args)
	}
}

func TestBuildDumpArgsDefaultsPortAndRejectsEmptyDatabase(t *testing.T) {
	args, err := BuildDumpArgs(&mysql.Config{User: "alice", Net: "tcp", Addr: "127.0.0.1", DBName: "db"})
	if err != nil {
		t.Fatalf("BuildDumpArgs: %v", err)
	}
	if !strings.Contains(strings.Join(args, " "), "--port=3306") {
		t.Fatalf("expected default port 3306: %v", args)
	}

	if _, err := BuildDumpArgs(&mysql.Config{User: "alice", DBName: "  "}); !errors.Is(err, ErrDatabaseName) {
		t.Fatalf("empty database name error = %v", err)
	}
	if _, err := BuildDumpArgs(nil); err == nil {
		t.Fatal("nil config should be rejected")
	}
}

func TestBuildDumpArgsUsesUnixSocket(t *testing.T) {
	args, err := BuildDumpArgs(&mysql.Config{
		User: "alice", Net: "unix", Addr: "/var/run/mysqld/mysqld.sock", DBName: "db",
	})
	if err != nil {
		t.Fatalf("BuildDumpArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--socket=/var/run/mysqld/mysqld.sock") {
		t.Fatalf("expected unix socket flag: %v", args)
	}
	if strings.Contains(joined, "--host=") || strings.Contains(joined, "--port=") {
		t.Fatalf("unix socket must not use host/port: %v", args)
	}
}

func TestMySQLDumperRejectsEmptyDatabase(t *testing.T) {
	dumper := NewMySQLDumper("u:p@tcp(127.0.0.1:3306)/?parseTime=true", "")
	if dumper.DatabaseName() != "" {
		t.Fatalf("DatabaseName = %q", dumper.DatabaseName())
	}
	err := dumper.Dump(context.Background(), io.Discard)
	if !errors.Is(err, ErrDatabaseName) {
		t.Fatalf("Dump error = %v, want ErrDatabaseName", err)
	}
}

func TestWithMySQLPasswordReplacesInheritedValue(t *testing.T) {
	env := withMySQLPassword([]string{"PATH=/bin", "MYSQL_PWD=old"}, "new")
	count := 0
	for _, entry := range env {
		if entry == "MYSQL_PWD=new" {
			count++
		}
		if entry == "MYSQL_PWD=old" {
			t.Fatalf("inherited MYSQL_PWD should be removed: %v", env)
		}
	}
	if count != 1 {
		t.Fatalf("expected one MYSQL_PWD entry, got %v", env)
	}
}

func TestResolveMysqldumpRejectsMissingConfiguredPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := ResolveMysqldumpPath(missing); !errors.Is(err, ErrMysqldumpNotFound) {
		t.Fatalf("expected ErrMysqldumpNotFound, got %v", err)
	}
}

func TestSplitHostPort(t *testing.T) {
	cases := []struct {
		in   string
		host string
		port string
	}{
		{"127.0.0.1:3306", "127.0.0.1", "3306"},
		{"127.0.0.1", "127.0.0.1", "3306"},
		{"[::1]:3307", "::1", "3307"},
		{"", "", ""},
	}
	for _, tc := range cases {
		host, port := splitHostPort(tc.in)
		if host != tc.host || port != tc.port {
			t.Errorf("splitHostPort(%q) = (%q,%q), want (%q,%q)", tc.in, host, port, tc.host, tc.port)
		}
	}
}
