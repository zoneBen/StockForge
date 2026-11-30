package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// ErrDatabaseName means the configured DSN does not name a database.
var ErrDatabaseName = errors.New("backup: database name is empty")

// ErrMysqldumpNotFound means no usable mysqldump binary could be resolved.
var ErrMysqldumpNotFound = errors.New("backup: mysqldump not found")

// ErrMysqlNotFound means no usable mysql client binary could be resolved.
var ErrMysqlNotFound = errors.New("backup: mysql client not found")

// DumpFunc streams a SQL dump into dest. It is injected so tests never need a
// real mysqldump binary or database.
type DumpFunc func(ctx context.Context, dest io.Writer) error

// RestoreFunc streams a SQL dump from src into the configured database. It is
// injected so restore tests never need a real mysql client or database.
type RestoreFunc func(ctx context.Context, src io.Reader) error

// MySQLDumper shells out to the MySQL command-line client. The password is
// passed through MYSQL_PWD and never appears in argv.
type MySQLDumper struct {
	dsn  string
	path string
}

// NewMySQLDumper builds a dumper for the given DSN. An empty path enables
// auto-detection.
func NewMySQLDumper(dsn, path string) *MySQLDumper {
	return &MySQLDumper{dsn: dsn, path: path}
}

// Dump writes a consistent, routines-and-triggers dump of the configured
// database to dest.
func (d *MySQLDumper) Dump(ctx context.Context, dest io.Writer) error {
	cfg, err := mysql.ParseDSN(d.dsn)
	if err != nil {
		return fmt.Errorf("parse database dsn: %w", err)
	}
	if strings.TrimSpace(cfg.DBName) == "" {
		return ErrDatabaseName
	}
	binary, err := ResolveMysqldumpPath(d.path)
	if err != nil {
		return err
	}
	args, err := BuildDumpArgs(cfg)
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = withMySQLPassword(os.Environ(), cfg.Passwd)
	cmd.Stdout = dest
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return fmt.Errorf("mysqldump failed: %w: %s", err, detail)
		}
		return fmt.Errorf("mysqldump failed: %w", err)
	}
	return nil
}

// DatabaseName returns the database named by the DSN, or "" when it cannot be
// parsed. It is used for the archive manifest.
func (d *MySQLDumper) DatabaseName() string {
	cfg, err := mysql.ParseDSN(d.dsn)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.DBName)
}

// BuildDumpArgs renders the mysqldump argv for a parsed DSN. The password is
// intentionally absent; callers pass it via MYSQL_PWD.
func BuildDumpArgs(cfg *mysql.Config) ([]string, error) {
	if cfg == nil {
		return nil, errors.New("backup: nil mysql config")
	}
	dbName := strings.TrimSpace(cfg.DBName)
	if dbName == "" {
		return nil, ErrDatabaseName
	}

	args := []string{
		"--single-transaction",
		"--quick",
		"--routines",
		"--triggers",
		"--default-character-set=utf8mb4",
	}

	if cfg.Net == "unix" {
		if addr := strings.TrimSpace(cfg.Addr); addr != "" {
			args = append(args, "--socket="+addr)
		}
	} else {
		host, port := splitHostPort(cfg.Addr)
		if host != "" {
			args = append(args, "--host="+host)
		}
		if port != "" {
			args = append(args, "--port="+port)
		}
	}
	if user := strings.TrimSpace(cfg.User); user != "" {
		args = append(args, "--user="+user)
	}
	args = append(args, "--databases", dbName)
	return args, nil
}

// BuildRestoreArgs renders the mysql argv for a parsed DSN. The password is
// passed via MYSQL_PWD and never appears in argv.
func BuildRestoreArgs(cfg *mysql.Config) ([]string, error) {
	if cfg == nil {
		return nil, errors.New("backup: nil mysql config")
	}
	dbName := strings.TrimSpace(cfg.DBName)
	if dbName == "" {
		return nil, ErrDatabaseName
	}

	args := []string{"--default-character-set=utf8mb4"}
	if cfg.Net == "unix" {
		if addr := strings.TrimSpace(cfg.Addr); addr != "" {
			args = append(args, "--socket="+addr)
		}
	} else {
		host, port := splitHostPort(cfg.Addr)
		if host != "" {
			args = append(args, "--host="+host)
		}
		if port != "" {
			args = append(args, "--port="+port)
		}
	}
	if user := strings.TrimSpace(cfg.User); user != "" {
		args = append(args, "--user="+user)
	}
	args = append(args, "--database="+dbName)
	return args, nil
}

// MySQLRestorer shells out to the mysql command-line client to replay a SQL
// dump. The password is passed through MYSQL_PWD and never appears in argv.
type MySQLRestorer struct {
	dsn  string
	path string
}

// NewMySQLRestorer builds a restorer for the given DSN. An empty path enables
// auto-detection.
func NewMySQLRestorer(dsn, path string) *MySQLRestorer {
	return &MySQLRestorer{dsn: dsn, path: path}
}

// Restore replays the SQL stream from src.
func (r *MySQLRestorer) Restore(ctx context.Context, src io.Reader) error {
	cfg, err := mysql.ParseDSN(r.dsn)
	if err != nil {
		return fmt.Errorf("parse database dsn: %w", err)
	}
	if strings.TrimSpace(cfg.DBName) == "" {
		return ErrDatabaseName
	}
	binary, err := ResolveMysqlPath(r.path)
	if err != nil {
		return err
	}
	args, err := BuildRestoreArgs(cfg)
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = withMySQLPassword(os.Environ(), cfg.Passwd)
	cmd.Stdin = src
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return fmt.Errorf("mysql restore failed: %w: %s", err, detail)
		}
		return fmt.Errorf("mysql restore failed: %w", err)
	}
	return nil
}

// ResolveMysqlPath returns the first usable mysql client binary: the explicit
// configuration, PATH, then the Windows embedded layout next to the server.
func ResolveMysqlPath(configured string) (string, error) {
	if configured = strings.TrimSpace(configured); configured != "" {
		if isRegularFile(configured) {
			return configured, nil
		}
		if resolved, err := exec.LookPath(configured); err == nil {
			return resolved, nil
		}
		return "", fmt.Errorf("%w: configured path %q does not exist", ErrMysqlNotFound, configured)
	}

	if resolved, err := exec.LookPath("mysql"); err == nil {
		return resolved, nil
	}

	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		candidates := []string{
			filepath.Join(dir, "mysql.exe"),
			filepath.Join(dir, "mysql"),
			filepath.Join(dir, "mysql", "bin", "mysql.exe"),
			filepath.Join(dir, "..", "mysql", "bin", "mysql.exe"),
		}
		for _, candidate := range candidates {
			if isRegularFile(candidate) {
				if abs, absErr := filepath.Abs(candidate); absErr == nil {
					return abs, nil
				}
				return candidate, nil
			}
		}
	}
	return "", ErrMysqlNotFound
}

// ResolveMysqldumpPath returns the first usable mysqldump binary: the explicit
// configuration, PATH, then the Windows embedded layout next to the server.
func ResolveMysqldumpPath(configured string) (string, error) {
	if configured = strings.TrimSpace(configured); configured != "" {
		if isRegularFile(configured) {
			return configured, nil
		}
		if resolved, err := exec.LookPath(configured); err == nil {
			return resolved, nil
		}
		return "", fmt.Errorf("%w: configured path %q does not exist", ErrMysqldumpNotFound, configured)
	}

	if resolved, err := exec.LookPath("mysqldump"); err == nil {
		return resolved, nil
	}

	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		candidates := []string{
			filepath.Join(dir, "mysqldump.exe"),
			filepath.Join(dir, "mysqldump"),
			filepath.Join(dir, "mysql", "bin", "mysqldump.exe"),
			filepath.Join(dir, "..", "mysql", "bin", "mysqldump.exe"),
		}
		for _, candidate := range candidates {
			if isRegularFile(candidate) {
				if abs, absErr := filepath.Abs(candidate); absErr == nil {
					return abs, nil
				}
				return candidate, nil
			}
		}
	}
	return "", ErrMysqldumpNotFound
}

// withMySQLPassword replaces any inherited MYSQL_PWD so the configured
// credential is the one mysqldump sees, regardless of platform env precedence.
func withMySQLPassword(environ []string, password string) []string {
	out := make([]string, 0, len(environ)+1)
	for _, entry := range environ {
		if strings.HasPrefix(entry, "MYSQL_PWD=") {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "MYSQL_PWD="+password)
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func splitHostPort(addr string) (string, string) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", ""
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		// A bare host (or an unusual form) still gets the MySQL default port.
		return addr, "3306"
	}
	if port == "" {
		port = "3306"
	}
	return host, port
}
