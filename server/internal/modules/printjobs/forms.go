package printjobs

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// paperForm is a named Windows print form (Print Server Properties → Forms).
// Matching a form by name lets SumatraPDF select the exact driver paper the
// user sees in a PDF viewer, which prints upright on impact printers.
type paperForm struct {
	Name     string
	WidthMM  float64
	HeightMM float64
}

type formListerFunc func(ctx context.Context) ([]paperForm, error)

// formDimensionRE extracts "241*140", "241x140", "241×140" and similar
// dimension-bearing form names. Names such as "A4 Fanfold 210 毫米 x 11 2/3"
// are intentionally not matched because their second number is inches.
var formDimensionRE = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:mm)?\s*[*x×-]\s*(\d+(?:\.\d+)?)`)

// listWindowsForms reads the global Windows print-form names. The registry
// read is fast and does not touch the printer, unlike DeviceCapabilities on a
// slow network queue.
func listWindowsForms(ctx context.Context) ([]paperForm, error) {
	runCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(runCtx, "powershell.exe",
		"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", formsScript).Output()
	if err != nil {
		return nil, fmt.Errorf("read Windows print forms: %w", err)
	}
	return decodeFormNames(out)
}

const formsScript = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$base = 'HKLM:\SYSTEM\CurrentControlSet\Control\Print\Forms'
if (Test-Path $base) {
  @(Get-ChildItem $base -ErrorAction Stop | ForEach-Object { [string]$_.PSChildName }) | ConvertTo-Json -Compress
} else { '[]' }
`

func decodeFormNames(raw []byte) ([]paperForm, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, nil
	}
	var names []string
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &names); err != nil {
			return nil, fmt.Errorf("decode Windows print forms: %w", err)
		}
	} else {
		var single string
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, fmt.Errorf("decode Windows print forms: %w", err)
		}
		names = append(names, single)
	}
	forms := make([]paperForm, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		match := formDimensionRE.FindStringSubmatch(name)
		if len(match) != 3 {
			continue
		}
		width, wErr := parseFormMM(match[1])
		height, hErr := parseFormMM(match[2])
		if wErr != nil || hErr != nil {
			continue
		}
		forms = append(forms, paperForm{Name: name, WidthMM: width, HeightMM: height})
	}
	return forms, nil
}

func parseFormMM(value string) (float64, error) {
	var parsed float64
	if _, err := fmt.Sscanf(value, "%f", &parsed); err != nil {
		return 0, err
	}
	return parsed, nil
}

// matchForm finds a named form matching the page size. The second return
// value reports whether the page should be printed in portrait orientation.
func matchForm(forms []paperForm, widthMM, heightMM float64) (string, bool, bool) {
	for _, form := range forms {
		if strings.TrimSpace(form.Name) == "" || strings.ContainsAny(form.Name, ",=") {
			continue
		}
		if approxMM(form.WidthMM, widthMM) && approxMM(form.HeightMM, heightMM) {
			return form.Name, true, true
		}
		if approxMM(form.WidthMM, heightMM) && approxMM(form.HeightMM, widthMM) {
			return form.Name, false, true
		}
	}
	return "", false, false
}
