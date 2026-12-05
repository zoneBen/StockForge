package printing

import (
	"strings"
	"testing"
)

func TestTextFilters(t *testing.T) {
	if got, err := truncateRunes(4, "测试商品名称"); err != nil || got != "测试商…" {
		t.Fatalf("truncate = %q, %v", got, err)
	}
	if got, err := truncateRunes(8, "短名称"); err != nil || got != "短名称" {
		t.Fatalf("short truncate = %q, %v", got, err)
	}
	if got, err := cutRunes(4, "测试商品名称"); err != nil || got != "测试商品" {
		t.Fatalf("cut = %q, %v", got, err)
	}
	if got, err := padNumber(5, "42"); err != nil || got != "00042" {
		t.Fatalf("pad = %q, %v", got, err)
	}
	if got, err := padNumber(5, "-42"); err != nil || got != "-00042" {
		t.Fatalf("negative pad = %q, %v", got, err)
	}
	if got, err := replaceText("有限公司=>公司", "示例有限公司"); err != nil || got != "示例公司" {
		t.Fatalf("replace = %q, %v", got, err)
	}
	if got := firstLine("第一行\n第二行"); got != "第一行" {
		t.Fatalf("firstline = %q", got)
	}
	if got := filterText("abc", func(s string) string { return s }); got != "abc" {
		t.Fatalf("filterText = %q", got)
	}
	if got := filterText(maskedValue{}, func(s string) string { return "changed" }); got != MaskedText {
		t.Fatalf("masked filterText = %q", got)
	}
}

func TestRenderHTMLAppliesTextFilters(t *testing.T) {
	model := TemplateModel{
		SchemaVersion: SchemaVersion,
		Page:          PageSpec{Size: "A4", Orientation: "PORTRAIT"},
		Theme:         ThemeSpec{FontFamily: "sans-serif", FontSize: 10, LineHeight: 1.4},
		Blocks: []Block{{
			Type: BlockBody,
			Blocks: []Block{
				textBlock("{{product.name | truncate 4}}", nil),
				textBlock("{{product.code | pad 6}}", nil),
				textBlock("{{product.name | replace 测试=>示例}}", nil),
			},
		}},
	}
	data := map[string]any{
		"product": map[string]any{"name": "测试商品名称", "code": "42"},
	}
	out, err := RenderHTML(&model, data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{"测试商…", "000042", "示例商品名称"} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered HTML missing %q: %s", want, out)
		}
	}
}

func TestValidateFilterArg(t *testing.T) {
	if err := validateFilterArg("truncate", "8"); err != nil {
		t.Fatalf("truncate 8: %v", err)
	}
	if err := validateFilterArg("truncate", "0"); err == nil {
		t.Fatal("truncate 0 should be rejected")
	}
	if err := validateFilterArg("truncate", ""); err == nil {
		t.Fatal("truncate without argument should be rejected")
	}
	if err := validateFilterArg("money", "x"); err == nil {
		t.Fatal("money with an argument should be rejected")
	}
	if err := validateFilterArg("replace", "only-old"); err == nil {
		t.Fatal("replace without => should be rejected")
	}
	if err := validateFilterArg("replace", "旧=>新"); err != nil {
		t.Fatalf("replace with =>: %v", err)
	}
}
