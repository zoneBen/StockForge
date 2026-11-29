package manufacturing

import (
	"database/sql"
	"testing"
)

func TestPersonRefNilForMissingID(t *testing.T) {
	if ref := personRef(sql.NullInt64{}, sql.NullString{String: "x", Valid: true}); ref != nil {
		t.Fatalf("expected nil ref, got %+v", ref)
	}
}

func TestPersonRefBuildsReference(t *testing.T) {
	ref := personRef(sql.NullInt64{Int64: 42, Valid: true}, sql.NullString{String: "张三", Valid: true})
	if ref == nil || ref.ID != "42" || ref.Name != "张三" {
		t.Fatalf("unexpected ref: %+v", ref)
	}
}
