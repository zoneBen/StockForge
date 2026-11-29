package files

import (
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

func TestRegisterBuildsOpenAPIWithoutPanicking(t *testing.T) {
	router := chi.NewRouter()
	cfg := huma.DefaultConfig("test", "1.0.0")
	cfg.CreateHooks = nil
	cfg.Transformers = nil
	cfg.OpenAPIPath = ""
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	api := humachi.New(router, cfg)
	Register(api, nil)

	doc := api.OpenAPI()
	for _, path := range []string{
		"/api/v1/files",
		"/api/v1/files/{id}/content",
		"/api/v1/products/{id}/media",
		"/api/v1/products/{id}/media/{mediaId}",
		"/api/v1/products/{id}/attachments",
		"/api/v1/products/{id}/attachments/{attachmentId}",
	} {
		if doc.Paths[path] == nil {
			t.Errorf("missing OpenAPI path %s", path)
		}
	}
}

func TestContentDisposition(t *testing.T) {
	got := contentDisposition("inline", "说明书 v1.pdf")
	if !strings.HasPrefix(got, `inline; filename="`) {
		t.Fatalf("unexpected disposition: %q", got)
	}
	if !strings.Contains(got, "filename*=UTF-8''") {
		t.Fatalf("missing RFC 5987 filename: %q", got)
	}
	if strings.ContainsAny(got, "\r\n") {
		t.Fatalf("header must not contain CR/LF: %q", got)
	}
	if !strings.Contains(got, "%E8%AF%B4%E6%98%8E%E4%B9%A6") {
		t.Fatalf("expected percent-encoded UTF-8 name: %q", got)
	}
}
