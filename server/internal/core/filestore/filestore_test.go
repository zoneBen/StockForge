package filestore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stockforge/server/internal/core/clock"
)

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"photo.png", "photo.png"},
		{"../../etc/passwd", "passwd"},
		{`C:\Users\me\manual.pdf`, "manual.pdf"},
		{"  spaced.txt  ", "spaced.txt"},
		{"...", "file"},
		{"", "file"},
		{"bad\x00name\x1f.txt", "badname.txt"},
	}
	for _, tc := range tests {
		if got := SanitizeFilename(tc.in); got != tc.want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	long := strings.Repeat("a", 300) + ".png"
	if got := SanitizeFilename(long); len([]rune(got)) != 200 {
		t.Errorf("long name should be truncated to 200 runes, got %d", len([]rune(got)))
	}
}

func TestExtension(t *testing.T) {
	tests := map[string]string{
		"photo.PNG":       ".png",
		"archive.tar.gz":  ".gz",
		"noext":           "",
		"weird.bad-ext":   "",
		"../../evil.JPEG": ".jpeg",
	}
	for name, want := range tests {
		if got := Extension(name); got != want {
			t.Errorf("Extension(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestSaveWritesUnderTenantDateAndHash(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 29, 10, 11, 12, 0, time.UTC)
	store, err := New(dir, clock.Func(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	content := []byte("hello product media")
	saved, err := store.Save(7, 12345, ".png", bytes.NewReader(content))
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	wantKey := "7/2026/11/12345.png"
	if saved.StorageKey != wantKey {
		t.Fatalf("storage key = %q, want %q", saved.StorageKey, wantKey)
	}
	if saved.SizeBytes != int64(len(content)) {
		t.Fatalf("size = %d, want %d", saved.SizeBytes, len(content))
	}
	sum := sha256.Sum256(content)
	if saved.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("sha256 mismatch: %s", saved.SHA256)
	}
	got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(wantKey)))
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("saved content mismatch")
	}
}

func TestOpenRejectsTraversal(t *testing.T) {
	store, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	if _, err := store.Open("../../etc/passwd"); err == nil {
		t.Fatal("expected traversal key to be rejected")
	}
}
