package printing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"

	"stockforge/server/internal/core/apperr"
)

// loadLogo returns the uploaded company logo bytes, or nil when none is set.
// It shares the tenant file loader used for the seal and named assets.
func (s *Service) loadLogo(ctx context.Context, tenantID int64, company CompanyProfile) ([]byte, error) {
	if company.LogoFileID == 0 {
		return nil, nil
	}
	if s.sealLoader == nil {
		return nil, internal(fmt.Errorf("company file loader is not configured"))
	}
	data, err := s.sealLoader(ctx, tenantID, company.LogoFileID)
	if err != nil {
		return nil, apperr.Validation("无法读取公司 Logo，请重新上传")
	}
	if len(data) == 0 {
		return nil, apperr.Validation("公司 Logo 文件为空，请重新上传")
	}
	return data, nil
}

// logoFingerprint hashes the logo bytes so a replaced logo invalidates cached
// PDFs even when the template version is unchanged.
func logoFingerprint(logo []byte) string {
	if len(logo) == 0 {
		return ""
	}
	sum := sha256.Sum256(logo)
	return "logo-" + hex.EncodeToString(sum[:8])
}

// attachLogoImage replaces the bundled default mark with the uploaded company
// logo. buildPrintData always seeds company.logo, so a missing upload keeps the
// built-in mark.
func attachLogoImage(data map[string]any, logo []byte) {
	if len(logo) == 0 {
		return
	}
	company, ok := data["company"].(map[string]any)
	if !ok {
		return
	}
	company["logo"] = "data:" + imageContentType(logo) + ";base64," +
		base64.StdEncoding.EncodeToString(logo)
}
