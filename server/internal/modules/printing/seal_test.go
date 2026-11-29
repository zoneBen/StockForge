package printing

import (
	"testing"
)

func TestValidateSealDefaultsAndBounds(t *testing.T) {
	spec := &SealSpec{Enabled: true, X: 145, Y: 228}
	page := PageSpec{Size: "A4", Orientation: "PORTRAIT"}
	if err := validateSeal(spec, page); err != nil {
		t.Fatalf("valid seal rejected: %v", err)
	}
	if spec.Page != "LAST" || spec.Width != 40 || spec.Opacity != 0.9 {
		t.Fatalf("defaults not applied: %+v", spec)
	}
	if err := validateSeal(&SealSpec{Enabled: true, Page: "SOMEWHERE", X: 10, Y: 10}, page); err == nil {
		t.Fatal("invalid page must fail")
	}
	if err := validateSeal(&SealSpec{Enabled: true, X: 200, Y: 10}, page); err == nil {
		t.Fatal("seal outside page width must fail")
	}
	if err := validateSeal(&SealSpec{Enabled: true, X: 10, Y: 10, Width: 1}, page); err == nil {
		t.Fatal("too-small width must fail")
	}
}

func TestSealFingerprint(t *testing.T) {
	if sealFingerprint(nil) != "" {
		t.Fatal("empty seal must have no fingerprint")
	}
	first := sealFingerprint([]byte("seal-a"))
	second := sealFingerprint([]byte("seal-b"))
	if first == "" || first == second {
		t.Fatalf("unexpected fingerprints: %q %q", first, second)
	}
}

func TestContractModelHasSeal(t *testing.T) {
	model := contractModel("销售合同")
	if model.Seal == nil || !model.Seal.Enabled || model.Seal.Page != "LAST" {
		t.Fatalf("contract seal missing: %+v", model.Seal)
	}
	if err := model.Validate(); err != nil {
		t.Fatalf("contract model invalid: %v", err)
	}
}
