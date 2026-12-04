package printing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"stockforge/server/internal/core/apperr"
)

// loadSeal returns the uploaded company seal bytes, or nil when none is set.
func (s *Service) loadSeal(ctx context.Context, tenantID int64, company CompanyProfile) ([]byte, error) {
	if company.SealFileID == 0 {
		return nil, nil
	}
	if s.sealLoader == nil {
		return nil, internal(fmt.Errorf("seal loader is not configured"))
	}
	data, err := s.sealLoader(ctx, tenantID, company.SealFileID)
	if err != nil {
		return nil, apperr.Validation("无法读取公司电子签章，请重新上传")
	}
	if len(data) == 0 {
		return nil, apperr.Validation("公司电子签章文件为空，请重新上传")
	}
	return data, nil
}

func sealFingerprint(seal []byte) string {
	if len(seal) == 0 {
		return ""
	}
	sum := sha256.Sum256(seal)
	return "seal-" + hex.EncodeToString(sum[:8])
}

func attachSealImage(data map[string]any, seal []byte) {
	if len(seal) == 0 {
		return
	}
	company, ok := data["company"].(map[string]any)
	if !ok {
		return
	}
	company["seal"] = "data:" + http.DetectContentType(seal) + ";base64," +
		base64.StdEncoding.EncodeToString(seal)
}

// sealPDFIfNeeded stamps the configured seal onto the rendered PDF.
func sealPDFIfNeeded(spec *SealSpec, seal, pdf []byte, page PageSpec) ([]byte, error) {
	if spec == nil || !spec.Enabled {
		return pdf, nil
	}
	if len(seal) == 0 {
		return nil, apperr.Validation("请先在公司信息中上传电子签章图片")
	}
	transformed := *spec
	scale, _, _ := page.PrintTransform()
	transformed.X, transformed.Y = page.TransformPoint(spec.X, spec.Y)
	transformed.Width = spec.Width * scale
	out, err := stampSeal(pdf, seal, transformed)
	if err != nil {
		return nil, apperr.Internal("cannot stamp the electronic seal").WithCause(err)
	}
	return out, nil
}

func stampSeal(pdf, seal []byte, spec SealSpec) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(seal))
	if err != nil || cfg.Width <= 0 {
		return nil, fmt.Errorf("seal must be a PNG or JPEG image")
	}
	// Coordinates and width are millimetres; PDF user space uses points.
	const mmToPt = 72.0 / 25.4
	widthPt := spec.Width * mmToPt
	scale := widthPt / float64(cfg.Width)
	xPt := spec.X * mmToPt
	yPt := spec.Y * mmToPt
	desc := fmt.Sprintf("pos:tl, off:%.3f %.3f, scale:%.6f abs, op:%.3f",
		xPt, -yPt, scale, spec.Opacity)

	wm, err := api.ImageWatermarkForReader(bytes.NewReader(seal), desc, true, false, types.POINTS)
	if err != nil {
		return nil, fmt.Errorf("prepare seal watermark: %w", err)
	}
	var selected []string
	switch spec.Page {
	case "FIRST":
		selected = []string{"1"}
	case "ALL":
		selected = nil
	default:
		selected = []string{"l"}
	}
	var out bytes.Buffer
	if err := api.AddWatermarks(bytes.NewReader(pdf), &out, selected, wm,
		model.NewDefaultConfiguration()); err != nil {
		return nil, fmt.Errorf("stamp seal: %w", err)
	}
	if out.Len() == 0 {
		return nil, fmt.Errorf("stamped PDF is empty")
	}
	return out.Bytes(), nil
}
