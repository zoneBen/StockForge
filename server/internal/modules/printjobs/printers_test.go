package printjobs

import "testing"

func TestDecodeWindowsPrintersArray(t *testing.T) {
	raw := []byte(`[{"name":"Office","is_default":false},{"name":"Reception","is_default":true}]`)
	got := decodeWindowsPrinters(raw)
	if len(got) != 2 {
		t.Fatalf("printers = %+v", got)
	}
	// Default printers sort first.
	if got[0].Name != "Reception" || !got[0].IsDefault || got[1].Name != "Office" {
		t.Fatalf("printers = %+v", got)
	}
}

func TestDecodeWindowsPrintersSingleObjectAndEmpty(t *testing.T) {
	single := decodeWindowsPrinters([]byte(`{"name":"Office","is_default":true}`))
	if len(single) != 1 || single[0].Name != "Office" || !single[0].IsDefault {
		t.Fatalf("single = %+v", single)
	}
	if empty := decodeWindowsPrinters([]byte("[]")); len(empty) != 0 {
		t.Fatalf("empty = %+v", empty)
	}
	if empty := decodeWindowsPrinters(nil); len(empty) != 0 {
		t.Fatalf("nil = %+v", empty)
	}
}

func TestParseLpstatPrinters(t *testing.T) {
	raw := "Office accepting requests since Mon 01 Jan 2024\n" +
		"Reception accepting requests since Tue 02 Jan 2024\n"
	got := parseLpstatPrinters(raw, "Reception")
	if len(got) != 2 {
		t.Fatalf("printers = %+v", got)
	}
	if got[0].Name != "Reception" || !got[0].IsDefault {
		t.Fatalf("default did not sort first: %+v", got)
	}
	if got[1].Name != "Office" || got[1].IsDefault {
		t.Fatalf("office = %+v", got[1])
	}
}

func TestParseLpstatDefault(t *testing.T) {
	cases := map[string]string{
		"system default destination: Office\n": "Office",
		"系统默认目标：前台\n":                          "前台",
		"no system default destination":        "",
		"":                                     "",
	}
	for raw, want := range cases {
		if got := parseLpstatDefault(raw); got != want {
			t.Fatalf("parseLpstatDefault(%q) = %q, want %q", raw, got, want)
		}
	}
}
