package printing

import (
	"strings"
	"testing"
	"time"
)

var testPNGBytes = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89,
}

func TestAttachCompanyAssetsBuildsNestedMap(t *testing.T) {
	data := SampleData(CompanyProfile{Name: "测试公司"}, nil, "测试", "OTHER_IN",
		time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC))
	attachCompanyAssets(data, []loadedCompanyAsset{
		{Code: "logo", Name: "公司 Logo", Data: testPNGBytes},
		{Code: "stamp2", Name: "第二枚印章", Data: testPNGBytes},
	})

	company, ok := data["company"].(map[string]any)
	if !ok {
		t.Fatal("company map missing")
	}
	assets, ok := company["asset"].(map[string]any)
	if !ok {
		t.Fatalf("company.asset is %T, want map", company["asset"])
	}
	uri, _ := assets["logo"].(string)
	if !strings.HasPrefix(uri, "data:image/png;base64,") {
		t.Fatalf("company.asset.logo = %q, want PNG data URI", uri)
	}
	list, ok := company["assets"].([]map[string]any)
	if !ok || len(list) != 2 {
		t.Fatalf("company.assets = %#v, want 2 entries", company["assets"])
	}
	if list[0]["code"] != "logo" || list[0]["name"] != "公司 Logo" {
		t.Fatalf("unexpected asset list entry: %#v", list[0])
	}
}

func TestCompanyAssetImageSourceValidatesAndRenders(t *testing.T) {
	for _, source := range []string{"company.asset.logo", "company.asset.logo_01"} {
		if err := validateImageSourceExpr(source); err != nil {
			t.Fatalf("%q rejected: %v", source, err)
		}
	}
	for _, source := range []string{
		"company.asset.Logo",
		"company.asset.logo-1",
		"company.asset.",
		"company.asset." + strings.Repeat("a", 33),
		"company.asset.logo/extra",
	} {
		if err := validateImageSourceExpr(source); err == nil {
			t.Fatalf("invalid asset source %q accepted", source)
		}
	}

	model := baseModel(Block{
		Type: BlockImage, Source: "company.asset.logo", Width: 50, Height: 50,
	})
	data := SampleData(CompanyProfile{Name: "测试公司"}, nil, "测试", "OTHER_IN",
		time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC))
	attachCompanyAssets(data, []loadedCompanyAsset{{Code: "logo", Name: "Logo", Data: testPNGBytes}})
	out, err := RenderHTML(&model, data)
	if err != nil {
		t.Fatalf("render asset image: %v", err)
	}
	if !strings.Contains(out, "data:image/png;base64,") {
		t.Fatalf("asset image not embedded:\n%s", out)
	}
}

func TestImageContentTypeDetectsWebP(t *testing.T) {
	webp := []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
	if got := imageContentType(webp); got != "image/webp" {
		t.Fatalf("imageContentType(webp) = %q, want image/webp", got)
	}
	if got := imageContentType(testPNGBytes); got != "image/png" {
		t.Fatalf("imageContentType(png) = %q, want image/png", got)
	}
	if got := imageContentType([]byte("not an image")); strings.HasPrefix(got, "image/") {
		t.Fatalf("text detected as %q", got)
	}
}

func TestCompanyAssetFingerprintChangesWithImage(t *testing.T) {
	a := []loadedCompanyAsset{{Code: "logo", Name: "Logo", Data: testPNGBytes}}
	before := companyAssetFingerprint(a)
	if before == "" {
		t.Fatal("empty fingerprint for assets")
	}
	changed := []loadedCompanyAsset{{Code: "logo", Name: "Logo", Data: append(append([]byte{}, testPNGBytes...), 0x01)}}
	if companyAssetFingerprint(changed) == before {
		t.Fatal("fingerprint did not change when image bytes changed")
	}
	if companyAssetFingerprint(nil) != "" {
		t.Fatal("empty asset list should have an empty fingerprint")
	}
}
