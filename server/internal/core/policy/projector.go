// Package policy implements the single output point for field-level masking
// (docs/08 §7.4). HIDDEN removes the JSON key, MASKED sets it to null,
// READONLY keeps the value (write endpoints reject edits separately).
package policy

import (
	"encoding/json"
	"reflect"
	"strings"

	"stockforge/server/internal/core/authx"
)

// Access values stored in sys_role_field_policy.
const (
	AccessVisible  = "VISIBLE"
	AccessMasked   = "MASKED"
	AccessHidden   = "HIDDEN"
	AccessReadonly = "READONLY"
)

// Projector applies field policies to response payloads.
type Projector struct{}

// New returns a projector.
func New() *Projector { return &Projector{} }

// Project walks payload via reflection and JSON tags, applying the policies
// configured for resource.
func (p *Projector) Project(resource string, payload any, caps *authx.Capabilities) any {
	if payload == nil {
		return nil
	}
	var policies map[string]string
	if caps != nil && caps.FieldPolicies != nil {
		policies = caps.FieldPolicies[resource]
	}
	if len(policies) == 0 {
		return payload
	}
	out, _ := projectValue(reflect.ValueOf(payload), policies)
	return out
}

func projectValue(v reflect.Value, policies map[string]string) (any, bool) {
	if !v.IsValid() {
		return nil, true
	}

	// Preserve custom JSON marshalers (time.Time, decimal.Decimal, ...).
	if v.Kind() != reflect.Ptr || !v.IsNil() {
		marshaler := reflect.TypeOf((*json.Marshaler)(nil)).Elem()
		if v.CanInterface() && v.Type().Implements(marshaler) {
			return v.Interface(), true
		}
		if v.CanAddr() && v.Addr().CanInterface() && v.Addr().Type().Implements(marshaler) {
			return v.Addr().Interface(), true
		}
	}

	switch v.Kind() {
	case reflect.Interface, reflect.Ptr:
		if v.IsNil() {
			return nil, true
		}
		return projectValue(v.Elem(), policies)
	case reflect.Struct:
		return projectStruct(v, policies), true
	case reflect.Slice, reflect.Array:
		out := make([]any, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			item, keep := projectValue(v.Index(i), policies)
			if keep {
				out = append(out, item)
			}
		}
		return out, true
	case reflect.Map:
		out := make(map[string]any, v.Len())
		iter := v.MapRange()
		for iter.Next() {
			key := iter.Key()
			if key.Kind() != reflect.String {
				out[reflectKey(key)] = iter.Value().Interface()
				continue
			}
			name := key.String()
			switch policies[name] {
			case AccessHidden:
				continue
			case AccessMasked:
				out[name] = nil
			default:
				item, keep := projectValue(iter.Value(), policies)
				if keep {
					out[name] = item
				}
			}
		}
		return out, true
	default:
		if !v.CanInterface() {
			return nil, false
		}
		return v.Interface(), true
	}
}

func projectStruct(v reflect.Value, policies map[string]string) map[string]any {
	out := make(map[string]any)
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		// encoding/json flattens anonymous structs without an explicit name,
		// including embedded unexported types (their exported fields promote).
		if field.Anonymous && isFlattened(field) {
			value, keep := projectValue(v.Field(i), policies)
			if !keep {
				continue
			}
			if nested, ok := value.(map[string]any); ok {
				for key, item := range nested {
					out[key] = item
				}
			} else if v.Field(i).CanInterface() {
				out[field.Name] = value
			}
			continue
		}
		if field.PkgPath != "" { // unexported
			continue
		}
		name, omitEmpty := jsonName(field)
		if name == "" {
			continue
		}
		if omitEmpty && isEmptyValue(v.Field(i)) {
			continue
		}
		switch policies[name] {
		case AccessHidden:
			continue
		case AccessMasked:
			out[name] = nil
			continue
		}
		value, keep := projectValue(v.Field(i), policies)
		if keep {
			out[name] = value
		}
	}
	return out
}

// isFlattened reports whether encoding/json would inline an anonymous field:
// no json tag, or only options such as ",omitempty".
func isFlattened(field reflect.StructField) bool {
	tag := field.Tag.Get("json")
	if tag == "-" {
		return false
	}
	if tag == "" {
		return true
	}
	return strings.HasPrefix(tag, ",")
}

func jsonName(field reflect.StructField) (string, bool) {
	tag := field.Tag.Get("json")
	if tag == "-" {
		return "", false
	}
	name := field.Name
	omitEmpty := false
	if tag != "" {
		parts := strings.Split(tag, ",")
		if parts[0] != "" {
			name = parts[0]
		}
		for _, opt := range parts[1:] {
			if opt == "omitempty" {
				omitEmpty = true
			}
		}
	}
	return name, omitEmpty
}

func isEmptyValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool:
		return !v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Interface, reflect.Ptr:
		return v.IsNil()
	}
	return false
}

func reflectKey(v reflect.Value) string {
	if v.Kind() == reflect.String {
		return v.String()
	}
	return "unknown"
}
