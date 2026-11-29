package printing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"stockforge/server/internal/core/apperr"
)

// loadedCompanyAsset is one named image after its bytes have been read.
type loadedCompanyAsset struct {
	Code string
	Name string
	Data []byte
}

// loadCompanyAssets reads every named company image through the same tenant
// file loader used for the electronic seal. A broken row is a hard error: a
// template that references company.asset.<code> must never silently print a
// different image or a blank block.
func (s *Service) loadCompanyAssets(ctx context.Context, tenantID int64) ([]loadedCompanyAsset, error) {
	assets, err := s.store.CompanyAssets(ctx, tenantID)
	if err != nil {
		return nil, internal(err)
	}
	if len(assets) == 0 {
		return nil, nil
	}
	if s.sealLoader == nil {
		return nil, internal(fmt.Errorf("company file loader is not configured"))
	}
	out := make([]loadedCompanyAsset, 0, len(assets))
	for _, asset := range assets {
		data, err := s.sealLoader(ctx, tenantID, asset.FileID)
		if err != nil {
			return nil, apperr.Validation("无法读取公司打印图片“" + asset.Name + "”，请重新上传")
		}
		if len(data) == 0 {
			return nil, apperr.Validation("公司打印图片“" + asset.Name + "”文件为空，请重新上传")
		}
		if base64.StdEncoding.EncodedLen(len(data)) > maxDataImageBytes {
			return nil, apperr.Validation("公司打印图片“" + asset.Name + "”过大，请压缩后重新上传")
		}
		contentType := imageContentType(data)
		if !strings.HasPrefix(contentType, "image/") {
			return nil, apperr.Validation("公司打印图片“" + asset.Name + "”不是有效的图片")
		}
		out = append(out, loadedCompanyAsset{Code: asset.Code, Name: asset.Name, Data: data})
	}
	return out, nil
}

// attachCompanyAssets adds company.asset.<code> data URIs plus a lightweight
// company.assets list to the print context.
func attachCompanyAssets(data map[string]any, assets []loadedCompanyAsset) {
	company, ok := data["company"].(map[string]any)
	if !ok {
		return
	}
	assetMap := make(map[string]any, len(assets))
	list := make([]map[string]any, 0, len(assets))
	for _, asset := range assets {
		contentType := imageContentType(asset.Data)
		if !strings.HasPrefix(contentType, "image/") {
			continue
		}
		assetMap[asset.Code] = "data:" + contentType + ";base64," +
			base64.StdEncoding.EncodeToString(asset.Data)
		list = append(list, map[string]any{"code": asset.Code, "name": asset.Name})
	}
	company["asset"] = assetMap
	company["assets"] = list
}

// imageContentType sniffs the supported image formats. Go's standard sniffer
// does not know WebP, so the RIFF/WEBP header is checked explicitly.
func imageContentType(data []byte) string {
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}
	return http.DetectContentType(data)
}

// companyAssetFingerprint hashes the image bytes and codes so changed assets
// invalidate cached PDFs even when the template version is unchanged.
func companyAssetFingerprint(assets []loadedCompanyAsset) string {
	if len(assets) == 0 {
		return ""
	}
	sorted := append([]loadedCompanyAsset(nil), assets...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Code < sorted[j].Code })
	h := sha256.New()
	for _, asset := range sorted {
		sum := sha256.Sum256(asset.Data)
		_, _ = fmt.Fprintf(h, "%s:%s:", asset.Code, hex.EncodeToString(sum[:]))
	}
	return "assets-" + hex.EncodeToString(h.Sum(nil)[:8])
}
