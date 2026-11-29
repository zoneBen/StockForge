package masterdata

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
)

func TestCategoryCycle(t *testing.T) {
	lookup := func(parents map[int64]int64) categoryParentLookup {
		return func(_ context.Context, id int64) (int64, bool, error) {
			parent, ok := parents[id]
			if !ok {
				return 0, false, nil
			}
			return parent, true, nil
		}
	}

	// 1 is the root; 2 -> 1; 3 -> 2; 4 is a separate root.
	base := map[int64]int64{1: 0, 2: 1, 3: 2, 4: 0}

	long := make(map[int64]int64, 151)
	for i := int64(0); i <= 150; i++ {
		if i == 0 {
			long[0] = 0
			continue
		}
		long[i] = i - 1
	}

	cases := []struct {
		name     string
		target   int64
		parent   int64
		parents  map[int64]int64
		wantCycl bool
	}{
		{name: "unrelated", target: 4, parent: 3, parents: base, wantCycl: false},
		{name: "self", target: 2, parent: 2, parents: base, wantCycl: true},
		{name: "direct", target: 1, parent: 2, parents: base, wantCycl: true},
		{name: "deep", target: 1, parent: 3, parents: base, wantCycl: true},
		{name: "root parent", target: 3, parent: 0, parents: base, wantCycl: false},
		{name: "missing parent", target: 1, parent: 9, parents: base, wantCycl: false},
		{name: "hop limit", target: 1, parent: 150, parents: long, wantCycl: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := categoryCycle(context.Background(), tc.target, tc.parent, lookup(tc.parents))
			if err != nil {
				t.Fatalf("categoryCycle: %v", err)
			}
			if got != tc.wantCycl {
				t.Fatalf("cycle = %v, want %v", got, tc.wantCycl)
			}
		})
	}
}

func TestParseProductIDs(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    []int64
		wantErr bool
	}{
		{name: "simple", raw: "1,2,3", want: []int64{1, 2, 3}},
		{name: "dedupe keeps order", raw: " 3, 1, 3,2 ", want: []int64{3, 1, 2}},
		{name: "empty", raw: "", wantErr: true},
		{name: "zero", raw: "0,1", wantErr: true},
		{name: "negative", raw: "-1", wantErr: true},
		{name: "non numeric", raw: "1,a", wantErr: true},
		{name: "blank segment", raw: "1,,2", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseProductIDs(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseProductIDs: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("ids = %v, want %v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("ids = %v, want %v", got, tc.want)
				}
			}
		})
	}

	var many []string
	for i := 1; i <= 201; i++ {
		many = append(many, strconv.Itoa(i))
	}
	if _, err := parseProductIDs(strings.Join(many, ",")); err == nil {
		t.Fatalf("expected error for 201 ids")
	}
}

func TestUpdateUnitValidation(t *testing.T) {
	svc := NewService(nil)
	actor := audit.Actor{TenantID: 1}
	cases := []struct {
		name     string
		unitName string
		decimals int
	}{
		{name: "blank name", unitName: "  ", decimals: 0},
		{name: "decimals negative", unitName: "个", decimals: -1},
		{name: "decimals too high", unitName: "个", decimals: 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.UpdateUnit(context.Background(), actor, 1, tc.unitName, tc.decimals)
			assertValidation(t, err)
		})
	}
}

func TestUpdateCategoryValidation(t *testing.T) {
	svc := NewService(nil)
	actor := audit.Actor{TenantID: 1}
	cases := []struct {
		name     string
		catName  string
		parentID int64
	}{
		{name: "blank name", catName: " ", parentID: 0},
		{name: "negative parent", catName: "分类", parentID: -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.UpdateCategory(context.Background(), actor, 1, tc.catName, tc.parentID, 0)
			assertValidation(t, err)
		})
	}
}

func TestPrimaryImageURLsWithoutSigner(t *testing.T) {
	out, err := NewService(nil).PrimaryImageURLs(context.Background(), 1, []int64{1, 2})
	if err != nil {
		t.Fatalf("PrimaryImageURLs: %v", err)
	}
	if out == nil || len(out) != 0 {
		t.Fatalf("expected empty non-nil slice, got %#v", out)
	}
}

func assertValidation(t *testing.T, err error) {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected app error, got %v", err)
	}
	if appErr.Code != apperr.CodeValidation {
		t.Fatalf("code = %s, want %s", appErr.Code, apperr.CodeValidation)
	}
}
