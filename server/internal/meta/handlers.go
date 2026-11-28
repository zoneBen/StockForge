package meta

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/policy"
)

// Info is returned by GET /api/v1/meta.
type Info struct {
	ServerVersion            string            `json:"server_version"`
	APIVersion               string            `json:"api_version"`
	SchemaVersion            int               `json:"schema_version"`
	PermissionCatalogVersion int               `json:"permission_catalog_version"`
	MinClientVersions        map[string]string `json:"min_client_version"`
}

// Deps carries metadata needed to render responses.
type Deps struct {
	ServerVersion     string
	MinClientVersions map[string]string
	Projector         *policy.Projector
}

var secured = []map[string][]string{{"bearerAuth": {}}}

// Register mounts metadata endpoints on the huma API.
func Register(api huma.API, deps Deps) {
	if deps.Projector == nil {
		deps.Projector = policy.New()
	}
	if deps.ServerVersion == "" {
		deps.ServerVersion = "0.0.0"
	}

	huma.Register(api, huma.Operation{
		OperationID: "meta.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/meta",
		Summary:     "Server version and client compatibility",
		Tags:        []string{"meta"},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[Info], error) {
		return httpx.NewItem(httpx.TraceFrom(ctx), Info{
			ServerVersion:            deps.ServerVersion,
			APIVersion:               "v1",
			SchemaVersion:            SchemaVersion,
			PermissionCatalogVersion: CatalogVersion,
			MinClientVersions:        deps.MinClientVersions,
		}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "meta.access-catalog",
		Method:      http.MethodGet,
		Path:        "/api/v1/meta/access-catalog",
		Summary:     "Permission tree, data-scope resources and maskable fields",
		Tags:        []string{"meta"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm("system.role.view")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[AccessCatalog], error) {
		return httpx.NewItem(httpx.TraceFrom(ctx), AccessCatalogData()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "meta.document-type.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/meta/document-types",
		Summary:     "List document type metadata",
		Tags:        []string{"meta"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm("meta.document_type.view")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[[]DocumentType], error) {
		caps := authx.CapabilitiesFrom(ctx)
		all := List()
		out := make([]DocumentType, 0, len(all))
		for _, dt := range all {
			out = append(out, filter(dt, caps))
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "meta.document-type.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/meta/document-types/{doc_type}",
		Summary:     "Get one document type metadata",
		Tags:        []string{"meta"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm("meta.document_type.view")},
	}, func(ctx context.Context, in *struct {
		DocType string `path:"doc_type" doc:"Document type code, e.g. PURCHASE_RECEIPT"`
	}) (*httpx.Item[DocumentType], error) {
		code := strings.ToUpper(strings.TrimSpace(in.DocType))
		dt, ok := Get(code)
		if !ok {
			return nil, apperr.NotFound("unknown document type: " + code)
		}
		caps := authx.CapabilitiesFrom(ctx)
		return httpx.NewItem(httpx.TraceFrom(ctx), filter(dt, caps)), nil
	})
}

// filter removes fields and actions the current user cannot see. Hidden field
// policies also remove the field definition entirely (docs/08 §6.4 rule 1).
func filter(dt DocumentType, caps *authx.Capabilities) DocumentType {
	resource := PolicyResource(dt)
	dt.HeaderFields = filterFields(dt.HeaderFields, resource, caps)
	dt.LineFields = filterFields(dt.LineFields, resource, caps)
	dt.CustomFields = filterFields(dt.CustomFields, resource, caps)

	if caps != nil {
		perms := make(map[string]string, len(dt.Permissions))
		for action, code := range dt.Permissions {
			if caps.Has(code) {
				perms[action] = code
			}
		}
		dt.Permissions = perms

		actions := make([]string, 0, len(dt.Actions))
		for _, action := range dt.Actions {
			if actionAllowed(action, dt.Permissions) {
				actions = append(actions, action)
			}
		}
		dt.Actions = actions
	}
	return dt
}

func filterFields(fields []FieldDef, resource string, caps *authx.Capabilities) []FieldDef {
	out := make([]FieldDef, 0, len(fields))
	for _, f := range fields {
		if f.FieldPolicy != "" && caps != nil && caps.FieldAccess(resource, f.FieldPolicy) == policy.AccessHidden {
			continue
		}
		out = append(out, f)
	}
	return out
}

func actionAllowed(action string, perms map[string]string) bool {
	switch action {
	case "save_draft", "submit":
		_, create := perms["create"]
		_, edit := perms["edit"]
		return create || edit
	case "approve", "unapprove":
		_, ok := perms["approve"]
		return ok
	case "void":
		_, ok := perms["void"]
		return ok
	case "print":
		_, ok := perms["view"]
		return ok
	default:
		return true
	}
}
