package manufacturing

import (
	"strconv"
	"strings"
	"time"

	"stockforge/server/internal/core/apperr"
)

func idString(id int64) string { return strconv.FormatInt(id, 10) }

func optionalID(id int64) *string {
	if id <= 0 {
		return nil
	}
	value := idString(id)
	return &value
}

func specPtr(spec string) *string {
	if strings.TrimSpace(spec) == "" {
		return nil
	}
	value := spec
	return &value
}

func dateString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	value := t.Format("2006-01-02")
	return &value
}

func timeString(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func timePtrString(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	value := t.UTC().Format(time.RFC3339)
	return &value
}

func nullableID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func nullString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func parseID(raw string, field string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, apperr.Validation(field + " is required")
	}
	id, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation(field + " must be a positive integer")
	}
	return id, nil
}
