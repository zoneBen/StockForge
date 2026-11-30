package notify

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"stockforge/server/internal/meta"
)

var placeholderRE = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.]+)\s*\}\}`)

// PlaceholderForMissing is rendered for an unknown/empty placeholder so the
// admin immediately sees which field the audit payload did not carry.
const PlaceholderForMissing = "—"

// RenderTemplate replaces {{ dotted.path }} placeholders with context values.
// Unknown or empty values render as PlaceholderForMissing.
func RenderTemplate(tmpl string, ctx map[string]any) string {
	tmpl = strings.TrimSpace(tmpl)
	if tmpl == "" {
		return ""
	}
	out := placeholderRE.ReplaceAllStringFunc(tmpl, func(token string) string {
		match := placeholderRE.FindStringSubmatch(token)
		if len(match) != 2 {
			return token
		}
		if value, ok := lookupValue(ctx, match[1]); ok {
			if s := stringValue(value); s != "" {
				return s
			}
		}
		return PlaceholderForMissing
	})
	return strings.TrimSpace(out)
}

// PayloadMap decodes an audit after/before JSON object. Non-object JSON
// becomes an empty map so callers never panic on array/scalar payloads.
func PayloadMap(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

// BuildTemplateContext merges the audit payload with stable event aliases used
// by the default templates.
func BuildTemplateContext(row AuditRow, payload map[string]any, def EventDef) map[string]any {
	ctx := make(map[string]any, len(payload)+12)
	for k, v := range payload {
		ctx[k] = v
	}
	ctx["event_key"] = def.Key
	ctx["entity_type"] = row.EntityType
	ctx["entity_id"] = strconv.FormatInt(row.EntityID, 10)
	ctx["action"] = strings.ToUpper(row.Action)
	ctx["action_label"] = actionLabel(row.Action)
	ctx["entity_label"] = EntityLabel(row.EntityType)
	ctx["actor_name"] = strings.TrimSpace(row.ActorName)
	if ctx["actor_name"] == "" {
		ctx["actor_name"] = PlaceholderForMissing
	}
	if docType, _ := ctx["doc_type"].(string); docType != "" {
		label := docType
		if dt, ok := meta.Get(docType); ok && dt.Name != "" {
			label = dt.Name
		}
		ctx["doc_type_label"] = label
	}
	if _, exists := ctx["doc_type_label"]; !exists {
		ctx["doc_type_label"] = EntityLabel(row.EntityType)
	}
	if _, exists := ctx["partner_name"]; !exists {
		if value, ok := lookupValue(ctx, "partner.name"); ok {
			ctx["partner_name"] = value
		} else if value, ok := lookupValue(ctx, "partner"); ok {
			if s := stringValue(value); s != "" {
				ctx["partner_name"] = s
			}
		}
	}
	return ctx
}

func lookupValue(root map[string]any, path string) (any, bool) {
	parts := strings.Split(path, ".")
	var current any = root
	for _, part := range parts {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func stringValue(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(value)
	case json.Number:
		return value.String()
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(value), 'f', -1, 32)
	case int:
		return strconv.Itoa(value)
	case int64:
		return strconv.FormatInt(value, 10)
	case int32:
		return strconv.FormatInt(int64(value), 10)
	case bool:
		if value {
			return "是"
		}
		return "否"
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

// truncateRunes shortens s to at most n runes, appending an ellipsis.
func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= n {
		return string(runes)
	}
	if n == 1 {
		return string(runes[:1])
	}
	return string(runes[:n-1]) + "…"
}
