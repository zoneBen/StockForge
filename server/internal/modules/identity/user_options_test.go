package identity

import "testing"

func TestParseUserOptionsPaginationDefaults(t *testing.T) {
	page, size, err := parseUserOptionsPagination("", "")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if page != 1 || size != 50 {
		t.Fatalf("defaults = %d/%d, want 1/50", page, size)
	}
}

func TestParseUserOptionsPaginationCapsPageSize(t *testing.T) {
	_, size, err := parseUserOptionsPagination("2", "9999")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if size != MaxUserOptionPageSize {
		t.Fatalf("page size = %d, want cap %d", size, MaxUserOptionPageSize)
	}
}

func TestParseUserOptionsPaginationRejectsInvalid(t *testing.T) {
	if _, _, err := parseUserOptionsPagination("0", ""); err == nil {
		t.Fatal("page 0 should be rejected")
	}
	if _, _, err := parseUserOptionsPagination("1", "abc"); err == nil {
		t.Fatal("non-numeric page_size should be rejected")
	}
}
