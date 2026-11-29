package printing

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"stockforge/server/internal/core/apperr"
)

func TestLoadLogo(t *testing.T) {
	ctx := context.Background()
	svc := &Service{}

	if got, err := svc.loadLogo(ctx, 1, CompanyProfile{}); err != nil || got != nil {
		t.Fatalf("no logo id should return nil, got %v err %v", got, err)
	}
	if _, err := svc.loadLogo(ctx, 1, CompanyProfile{LogoFileID: 5}); err == nil {
		t.Fatal("logo id without a configured loader must fail")
	}

	svc.sealLoader = func(ctx context.Context, tenantID, fileID int64) ([]byte, error) {
		return nil, fmt.Errorf("missing file")
	}
	_, err := svc.loadLogo(ctx, 1, CompanyProfile{LogoFileID: 5})
	if err == nil || !strings.Contains(err.Error(), "无法读取公司 Logo") {
		t.Fatalf("loader error = %v", err)
	}

	svc.sealLoader = func(ctx context.Context, tenantID, fileID int64) ([]byte, error) {
		return []byte{}, nil
	}
	_, err = svc.loadLogo(ctx, 1, CompanyProfile{LogoFileID: 5})
	if err == nil || !strings.Contains(err.Error(), "公司 Logo 文件为空") {
		t.Fatalf("empty logo error = %v", err)
	}

	raw := layerTestPNG(t, 8, 8)
	svc.sealLoader = func(ctx context.Context, tenantID, fileID int64) ([]byte, error) {
		return raw, nil
	}
	got, err := svc.loadLogo(ctx, 1, CompanyProfile{LogoFileID: 5})
	if err != nil {
		t.Fatalf("load logo: %v", err)
	}
	if len(got) != len(raw) {
		t.Fatalf("logo bytes = %d, want %d", len(got), len(raw))
	}
}

func TestLogoFingerprintAndAttach(t *testing.T) {
	if logoFingerprint(nil) != "" {
		t.Fatal("empty logo must have no fingerprint")
	}
	raw := layerTestPNG(t, 8, 8)
	fp := logoFingerprint(raw)
	if !strings.HasPrefix(fp, "logo-") || fp != logoFingerprint(raw) {
		t.Fatalf("unexpected logo fingerprint %q", fp)
	}

	data := buildPrintData(CompanyProfile{Name: "测试公司"}, nil, nil, nil, "制单人",
		PageInfo{Current: 1, Total: 1}, time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))
	company := data["company"].(map[string]any)
	defaultLogo, _ := company["logo"].(string)
	if defaultLogo == "" {
		t.Fatal("buildPrintData should seed the default logo")
	}
	attachLogoImage(data, nil)
	if company["logo"] != defaultLogo {
		t.Fatal("attachLogoImage without bytes must keep the default logo")
	}
	attachLogoImage(data, raw)
	logo, _ := company["logo"].(string)
	if !strings.HasPrefix(logo, "data:image/png;base64,") {
		t.Fatalf("attached logo = %.40q", logo)
	}
}

func TestLoadLogoValidationErrorIsAppError(t *testing.T) {
	svc := &Service{sealLoader: func(ctx context.Context, tenantID, fileID int64) ([]byte, error) {
		return nil, fmt.Errorf("missing")
	}}
	_, err := svc.loadLogo(context.Background(), 1, CompanyProfile{LogoFileID: 9})
	if _, ok := apperr.As(err); !ok {
		t.Fatalf("logo error is not an app error: %v", err)
	}
}
