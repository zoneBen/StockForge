package license

import (
	"context"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/licensekit"
	"stockforge/server/internal/modules/license/assets"
)

type fakeVerifier struct {
	payload *licensekit.Payload
	err     error
}

func (f fakeVerifier) Verify(context.Context, []byte, licensekit.Profile, time.Time) (*Verification, error) {
	return &Verification{Payload: f.payload, MachineScoreBP: 10000}, f.err
}

func issuedLicense(t *testing.T, mutate func(*licensekit.IssueOptions)) ([]byte, *licensekit.Payload) {
	t.Helper()
	key, err := licensekit.GenerateKeyPair()
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	opts := licensekit.IssueOptions{
		PrivateKeyHex:  key.PrivateHex,
		Customer:       "测试客户",
		Edition:        "multi",
		Mobile:         true,
		DesktopClients: 5,
		MobileClients:  3,
		Now:            func() time.Time { return time.Unix(1765000000, 0) },
	}
	if mutate != nil {
		mutate(&opts)
	}
	file, payload, err := licensekit.Issue(opts)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return file.Bytes(), payload
}

func TestServiceMissingLicense(t *testing.T) {
	svc, err := New(Options{Dir: t.TempDir(), Verifier: fakeVerifier{}, Now: clock.System{}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	status := svc.Status(context.Background())
	if status.State != StateMissing || status.Valid {
		t.Fatalf("status = %+v", status)
	}
	if len(status.MachineCode) != 64 {
		t.Fatalf("machine code = %q", status.MachineCode)
	}
	if status.Limits.DesktopClients != 1 || status.Limits.MobileClients != 0 {
		t.Fatalf("limits = %+v", status.Limits)
	}
	if svc.AllowsBusiness(context.Background()) {
		t.Fatal("missing license must not allow business")
	}
}

func TestServiceImportExport(t *testing.T) {
	data, payload := issuedLicense(t, nil)
	dir := t.TempDir()
	svc, err := New(Options{Dir: dir, Verifier: fakeVerifier{payload: payload}, Now: clock.System{}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	status, err := svc.Import(context.Background(), data)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if !status.Valid || status.Edition != "multi" || status.Customer != "测试客户" {
		t.Fatalf("status = %+v", status)
	}
	if status.Limits.DesktopClients != 5 || status.Limits.MobileClients != 3 {
		t.Fatalf("limits = %+v", status.Limits)
	}
	if !svc.AllowsBusiness(context.Background()) {
		t.Fatal("valid license must allow business")
	}

	export, err := svc.Export()
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	decoded, err := base64.StdEncoding.DecodeString(export.LicenseBase64)
	if err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if string(decoded) != string(data) {
		t.Fatal("exported bytes differ from imported bytes")
	}

	// A fresh service loads the file from disk.
	reloaded, err := New(Options{Dir: dir, Verifier: fakeVerifier{payload: payload}, Now: clock.System{}})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reloaded.Status(context.Background()).Valid {
		t.Fatal("reloaded license should be valid")
	}
}

func TestServiceRejectsProductMismatch(t *testing.T) {
	data, payload := issuedLicense(t, func(opts *licensekit.IssueOptions) {
		opts.Product = "another-product"
	})
	svc, err := New(Options{Dir: t.TempDir(), Verifier: fakeVerifier{payload: payload}, Now: clock.System{}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if _, err := svc.Import(context.Background(), data); err == nil {
		t.Fatal("expected product mismatch error")
	}
}

func TestServiceShowsExpiredLicense(t *testing.T) {
	expires := int64(1765000100)
	data, payload := issuedLicense(t, func(opts *licensekit.IssueOptions) {
		opts.NotBefore = ptr(1765000000)
		opts.ExpiresAt = &expires
	})
	svc, err := New(Options{Dir: t.TempDir(), Verifier: fakeVerifier{payload: payload}, Now: clock.System{}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	status, err := svc.Import(context.Background(), data)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if status.Valid || status.State != StateExpired {
		t.Fatalf("status = %+v", status)
	}
	if status.ExpiresAt == nil || *status.ExpiresAt != expires {
		t.Fatalf("expires_at = %v", status.ExpiresAt)
	}
}

func TestServiceRejectsVerifierError(t *testing.T) {
	data, payload := issuedLicense(t, nil)
	svc, err := New(Options{
		Dir: t.TempDir(),
		Verifier: fakeVerifier{payload: payload, err: &licensekit.Error{
			Code: licensekit.CodeMachineMismatch, Message: "mismatch",
		}},
		Now: clock.System{},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if _, err := svc.Import(context.Background(), data); err == nil {
		t.Fatal("expected import failure")
	}
}

func TestServiceImportsTrustedFixtureWithWasm(t *testing.T) {
	data, err := os.ReadFile("testdata/trusted.sigil")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	ctx := context.Background()
	verifier, err := NewWasmVerifier(ctx, assets.CoreWasm, assets.CoreSM3)
	if err != nil {
		t.Fatalf("load core: %v", err)
	}
	defer verifier.Close(ctx)

	svc, err := New(Options{
		Dir: t.TempDir(), Verifier: verifier, Now: clock.System{},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	status, err := svc.Import(ctx, data)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if !status.Valid || status.Edition != "multi" || status.LicenseID != "SF-FIXTURE-0001" {
		t.Fatalf("status = %+v", status)
	}
	if status.Limits.DesktopClients != 5 || status.Limits.MobileClients != 3 {
		t.Fatalf("limits = %+v", status.Limits)
	}
	if !svc.AllowsBusiness(ctx) {
		t.Fatal("valid license must allow business")
	}
}

func TestServiceImportsSealedFixtureWithWasm(t *testing.T) {
	raw, err := os.ReadFile("testdata/trusted.sigil")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	sealed, err := licensekit.Seal(raw)
	if err != nil {
		t.Fatalf("seal fixture: %v", err)
	}
	ctx := context.Background()
	verifier, err := NewWasmVerifier(ctx, assets.CoreWasm, assets.CoreSM3)
	if err != nil {
		t.Fatalf("load core: %v", err)
	}
	defer verifier.Close(ctx)

	dir := t.TempDir()
	svc, err := New(Options{Dir: dir, Verifier: verifier, Now: clock.System{}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	status, err := svc.Import(ctx, sealed)
	if err != nil {
		t.Fatalf("import sealed: %v", err)
	}
	if !status.Valid || status.LicenseID != "SF-FIXTURE-0001" {
		t.Fatalf("status = %+v", status)
	}
	export, err := svc.Export()
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	exported, err := base64.StdEncoding.DecodeString(export.LicenseBase64)
	if err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if !licensekit.IsSealed(exported) {
		t.Fatal("exported license must stay encrypted")
	}
	reloaded, err := New(Options{Dir: dir, Verifier: verifier, Now: clock.System{}})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reloaded.Status(ctx).Valid {
		t.Fatal("sealed license must verify after restart")
	}
}

func TestServiceMachineFileIsSealed(t *testing.T) {
	svc, err := New(Options{Dir: t.TempDir(), Verifier: fakeVerifier{}, Now: clock.System{}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	file, err := svc.MachineFile()
	if err != nil {
		t.Fatalf("machine file: %v", err)
	}
	if file.FileName != "stockforge-machine.sfm" {
		t.Fatalf("file name = %s", file.FileName)
	}
	data, err := base64.StdEncoding.DecodeString(file.ContentBase64)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !licensekit.IsSealed(data) {
		t.Fatal("machine file must be sealed")
	}
	plain, err := licensekit.Open(data)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !strings.Contains(string(plain), "machine_id") {
		t.Fatalf("machine profile missing: %s", plain)
	}
}

func TestMiddlewareHelpers(t *testing.T) {
	if !validClientID("12345678-abcd-ef00-1122-334455667788") {
		t.Fatal("uuid style id should be valid")
	}
	for _, value := range []string{"", "ab", "has space", "bad/slash", strings.Repeat("a", 129)} {
		if validClientID(value) {
			t.Fatalf("%q should be invalid", value)
		}
	}
	for _, value := range []string{"127.0.0.1", "::1", "127.5.6.7"} {
		if !isLoopbackIP(value) {
			t.Fatalf("%q should be loopback", value)
		}
	}
	if isLoopbackIP("192.168.1.10") {
		t.Fatal("LAN address is not loopback")
	}
	if NormalizeClientType("MOBILE") != ClientTypeMobile || NormalizeClientType("android") != ClientTypeMobile {
		t.Fatal("mobile type mapping")
	}
	if NormalizeClientType("browser") != ClientTypeDesktop {
		t.Fatal("browser maps to desktop")
	}
	for _, path := range []string{
		"/api/v1/auth/login",
		"/api/v1/auth/refresh",
		"/api/v1/me",
		"/api/v1/system/license",
		"/api/v1/system/license/clients",
	} {
		if !licenseExemptPath(path) {
			t.Fatalf("%s should be license-exempt", path)
		}
	}
	if licenseExemptPath("/api/v1/products") {
		t.Fatal("business path must not be exempt")
	}

	svc, err := New(Options{Dir: t.TempDir(), Verifier: fakeVerifier{}, Now: clock.System{}})
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	if !svc.isLocalIP("127.0.0.1") || !svc.isLocalIP("::1") {
		t.Fatal("loopback addresses must be local")
	}
	if svc.isLocalIP("192.0.2.10") {
		t.Fatal("TEST-NET address must not be local")
	}
}

func ptr(value int64) *int64 { return &value }
