package printjobs

import (
	"context"
	"encoding/json"
	"log/slog"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"unicode/utf8"
)

// PrinterDTO is one printer known to the server. Clients use it to choose a
// target for a queued print job.
type PrinterDTO struct {
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
}

// PrinterLister enumerates printers installed on the server host. It must
// return an empty list (and no error) when the host has no printers.
type PrinterLister interface {
	List(ctx context.Context) ([]PrinterDTO, error)
}

// commandRunner runs a fixed executable with argv (never a shell).
type commandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// SystemPrinterLister discovers printers with PowerShell on Windows and
// lpstat on Linux/macOS. Scripts and arguments are fixed constants, so user
// input never reaches a command line.
type SystemPrinterLister struct {
	logger *slog.Logger
	run    commandRunner
	goos   string
}

// NewSystemPrinterLister builds a lister for the current host.
func NewSystemPrinterLister(logger *slog.Logger) *SystemPrinterLister {
	return &SystemPrinterLister{
		logger: logger, run: defaultCommandRunner, goos: runtime.GOOS,
	}
}

func defaultCommandRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// List returns installed printers with the system default flagged first.
func (l *SystemPrinterLister) List(ctx context.Context) ([]PrinterDTO, error) {
	goos := l.goos
	if goos == "" {
		goos = runtime.GOOS
	}
	if goos == "windows" {
		return l.listWindows(ctx), nil
	}
	return l.listUnix(ctx), nil
}

// windowsPrinterScript is a fixed PowerShell program. It never interpolates
// caller input; the only variable is the local default printer name.
//
// It deliberately uses System.Drawing's InstalledPrinters rather than
// Get-Printer: a per-user network connection can be listed by Get-Printer
// under a friendly name (e.g. "EpsonLQ630K") while GDI/winspool — and
// therefore SumatraPDF, `-print-to` and OpenPrinter — only accepts the
// connection name (e.g. "\\192.168.0.28\EpsonLQ630K"). Returning the GDI name
// keeps the server's printer list usable for actual printing.
const windowsPrinterScript = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
try { Add-Type -AssemblyName System.Drawing } catch {}
$defaultName = ''
try {
  $default = Get-CimInstance Win32_Printer -Filter "Default=True" -ErrorAction Stop | Select-Object -First 1
  if ($default) { $defaultName = [string]$default.Name }
} catch {}
$printers = @()
try {
  $printers = @([System.Drawing.Printing.PrinterSettings]::InstalledPrinters | ForEach-Object { [string]$_ })
} catch {}
if ($printers.Count -eq 0) {
  try {
    $printers = @(Get-CimInstance Win32_Printer -ErrorAction Stop | ForEach-Object { [string]$_.Name })
  } catch {}
}
$rows = @($printers | ForEach-Object { [pscustomobject]@{ name = $_; is_default = ($_ -eq $defaultName) } })
if ($rows.Count -eq 0) { '[]' } else { $rows | ConvertTo-Json -Compress }
`

func (l *SystemPrinterLister) listWindows(ctx context.Context) []PrinterDTO {
	out, err := l.run(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", windowsPrinterScript)
	if err != nil {
		// Prefer PowerShell 7 when Windows PowerShell is absent.
		out, err = l.run(ctx, "pwsh", "-NoProfile", "-NonInteractive", "-Command", windowsPrinterScript)
	}
	if err != nil {
		l.warn("list printers with PowerShell failed", err)
		return []PrinterDTO{}
	}
	printers := decodeWindowsPrinters(out)
	if len(printers) == 0 {
		l.warn("no printers reported by PowerShell", nil)
	}
	return printers
}

// decodeWindowsPrinters accepts both the array and single-object shapes that
// ConvertTo-Json produces, and ignores malformed output.
func decodeWindowsPrinters(raw []byte) []PrinterDTO {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return []PrinterDTO{}
	}
	printers := make([]PrinterDTO, 0)
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &printers); err != nil {
			return []PrinterDTO{}
		}
	} else {
		var single PrinterDTO
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return []PrinterDTO{}
		}
		printers = append(printers, single)
	}
	return normalizePrinters(printers)
}

func (l *SystemPrinterLister) listUnix(ctx context.Context) []PrinterDTO {
	names, err := l.run(ctx, "lpstat", "-a")
	if err != nil {
		// No CUPS/lpstat or no configured printers: report an empty list.
		l.warn("list printers with lpstat failed", err)
		return []PrinterDTO{}
	}
	defaultName := ""
	if out, err := l.run(ctx, "lpstat", "-d"); err == nil {
		defaultName = parseLpstatDefault(string(out))
	}
	return parseLpstatPrinters(string(names), defaultName)
}

// parseLpstatPrinters reads the `lpstat -a` output. Each line starts with the
// printer queue name, followed by "accepting requests since ...".
func parseLpstatPrinters(raw, defaultName string) []PrinterDTO {
	printers := make([]PrinterDTO, 0)
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		name := strings.TrimSpace(fields[0])
		if name == "" {
			continue
		}
		printers = append(printers, PrinterDTO{
			Name: name, IsDefault: name == defaultName,
		})
	}
	return normalizePrinters(printers)
}

// parseLpstatDefault reads `lpstat -d` ("system default destination: NAME").
// CUPS output is localised, so the value is taken after the last colon.
func parseLpstatDefault(raw string) string {
	line := strings.TrimSpace(raw)
	if line == "" {
		return ""
	}
	index := strings.LastIndexAny(line, ":：")
	if index < 0 {
		return ""
	}
	_, size := utf8.DecodeRuneInString(line[index:])
	if size <= 0 {
		return ""
	}
	return strings.TrimSpace(line[index+size:])
}

func normalizePrinters(printers []PrinterDTO) []PrinterDTO {
	seen := make(map[string]struct{}, len(printers))
	out := make([]PrinterDTO, 0, len(printers))
	for _, printer := range printers {
		name := strings.TrimSpace(printer.Name)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, PrinterDTO{Name: name, IsDefault: printer.IsDefault})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (l *SystemPrinterLister) warn(message string, err error) {
	if l == nil || l.logger == nil {
		return
	}
	if err == nil {
		l.logger.Warn(message)
		return
	}
	l.logger.Warn(message, slog.Any("error", err))
}
