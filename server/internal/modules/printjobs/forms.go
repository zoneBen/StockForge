package printjobs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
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
var formDimensionRE = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:mm|毫米|公厘)?\s*[*x×-]\s*(\d+(?:\.\d+)?)`)

// listWindowsForms reads the global Windows print-form names. The registry
// read is fast and does not touch the printer, unlike DeviceCapabilities on a
// slow network queue.
func listWindowsForms(ctx context.Context) ([]paperForm, error) {
	if runtime.GOOS != "windows" {
		return standardPaperForms, nil
	}
	runCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(runCtx, "powershell.exe",
		"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", formsScript).Output()
	if err != nil {
		return nil, fmt.Errorf("read Windows print forms: %w", err)
	}
	forms, err := decodeFormNames(out)
	if err != nil {
		return nil, err
	}
	return append(forms, standardPaperForms...), nil
}

// listPrinterForms asks the installed driver for the paper sizes it actually
// exposes. Label printers such as the HPRT D35PBT often define custom media in
// their DEVMODE only; those sizes are invisible in the global Forms registry
// but appear in PrinterSettings.PaperSizes.
func listPrinterForms(ctx context.Context, printer string) ([]paperForm, error) {
	name := strings.TrimSpace(printer)
	if name == "" || runtime.GOOS != "windows" {
		return nil, nil
	}
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "powershell.exe",
		"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", printerFormsScript)
	cmd.Env = append(os.Environ(), "STOCKFORGE_PRINTER_NAME="+name)
	out, err := cmd.Output()
	if err != nil {
		// A slow or offline queue must not hide the global forms list.
		return nil, nil
	}
	return decodePrinterForms(out)
}

type printerFormJSON struct {
	Name   string  `json:"name"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func decodePrinterForms(raw []byte) ([]paperForm, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return nil, nil
	}
	var rows []printerFormJSON
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &rows); err != nil {
			return nil, fmt.Errorf("decode printer paper sizes: %w", err)
		}
	} else {
		var single printerFormJSON
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, fmt.Errorf("decode printer paper sizes: %w", err)
		}
		rows = append(rows, single)
	}
	out := make([]paperForm, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row.Name)
		if name == "" || row.Width <= 0 || row.Height <= 0 {
			continue
		}
		// System.Drawing uses hundredths of an inch.
		out = append(out, paperForm{
			Name:     name,
			WidthMM:  roundMM(row.Width * 0.254),
			HeightMM: roundMM(row.Height * 0.254),
		})
	}
	return out, nil
}

func roundMM(value float64) float64 {
	return float64(int(value*10+0.5)) / 10
}

// mergeForms combines printer-specific and global forms, keeping the first
// occurrence of each name so driver dimensions win.
func mergeForms(groups ...[]paperForm) []paperForm {
	seen := make(map[string]struct{})
	out := make([]paperForm, 0)
	for _, group := range groups {
		for _, form := range group {
			name := strings.TrimSpace(form.Name)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			form.Name = name
			out = append(out, form)
		}
	}
	return out
}

const printerFormsScript = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Drawing
$name = $env:STOCKFORGE_PRINTER_NAME
if ([string]::IsNullOrWhiteSpace($name)) { '[]'; exit }
$settings = New-Object System.Drawing.Printing.PrinterSettings
$settings.PrinterName = $name
if (-not $settings.IsValid) { '[]'; exit }
@($settings.PaperSizes | ForEach-Object {
  [PSCustomObject]@{ name = [string]$_.PaperName; width = [double]$_.Width; height = [double]$_.Height }
}) | ConvertTo-Json -Compress
`

// standardPaperForms are DMPAPER names that are not stored in the Windows
// Forms registry. They are valid values for SumatraPDF's paper= setting.
var standardPaperForms = []paperForm{
	{Name: "A3", WidthMM: 297, HeightMM: 420},
	{Name: "A4", WidthMM: 210, HeightMM: 297},
	{Name: "A5", WidthMM: 148, HeightMM: 210},
	{Name: "Letter", WidthMM: 215.9, HeightMM: 279.4},
	{Name: "Legal", WidthMM: 215.9, HeightMM: 355.6},
}

// findForm matches a form by name, case-insensitively.
func findForm(forms []paperForm, name string) (paperForm, bool) {
	want := strings.TrimSpace(name)
	for _, form := range forms {
		if strings.EqualFold(strings.TrimSpace(form.Name), want) {
			return form, true
		}
	}
	return paperForm{}, false
}

// PaperUnavailableError reports that a template/print-time paper no longer
// exists on this computer. The message lists the current forms so the UI can
// ask the user to pick another one.
type PaperUnavailableError struct {
	Paper     string
	Available []paperForm
}

func (e *PaperUnavailableError) Error() string {
	names := make([]string, 0, len(e.Available))
	for _, form := range e.Available {
		if strings.TrimSpace(form.Name) != "" {
			names = append(names, form.Name)
		}
	}
	available := strings.Join(names, "、")
	if available == "" {
		available = "未读取到"
	}
	return fmt.Sprintf(
		"打印纸张「%s」已不存在或已改名。当前可用纸张：%s。请在打印设置中重新选择纸张，或重新创建该纸张规格。",
		e.Paper, available)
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
		// Inch-based names such as "4 x 3 inchs" or "8 1/2 x 11 英寸" parse as
		// tiny millimetre values; drop implausible rows so the UI does not show
		// nonsense dimensions. Genuine forms are at least 50 mm per side.
		if width < 20 || height < 20 || width > 600 || height > 1000 {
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
