package masterdata

import (
	"strings"
	"testing"
)

func TestNormalizeCourierInput(t *testing.T) {
	t.Run("trims and accepts", func(t *testing.T) {
		in := CourierInput{Code: "  SF ", Name: " 顺丰速运 ", Phone: " 95338 "}
		if err := normalizeCourierInput(&in); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if in.Code != "SF" || in.Name != "顺丰速运" || in.Phone != "95338" {
			t.Fatalf("unexpected normalized input: %+v", in)
		}
	})

	t.Run("requires code and name", func(t *testing.T) {
		in := CourierInput{Code: " ", Name: "顺丰"}
		if err := normalizeCourierInput(&in); err == nil {
			t.Fatal("expected validation error for empty code")
		}
		in = CourierInput{Code: "SF", Name: " "}
		if err := normalizeCourierInput(&in); err == nil {
			t.Fatal("expected validation error for empty name")
		}
	})

	t.Run("rejects oversized fields", func(t *testing.T) {
		in := CourierInput{Code: "SF", Name: strings.Repeat("长", 65)}
		if err := normalizeCourierInput(&in); err == nil {
			t.Fatal("expected validation error for oversized name")
		}
	})
}
