package printjobs

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Dispatcher sends a spooled PDF to a printer. Implementations must not use a
// shell; arguments are passed as argv.
type Dispatcher interface {
	Print(ctx context.Context, file string, copies int, printer, paperName string) error
}

// CommandDispatcher invokes a configured argv template. {file} and {printer}
// are replaced per argument; an empty printer removes the placeholder and a
// preceding "-d" (lp style).
type CommandDispatcher struct {
	argv    []string
	timeout time.Duration
	logger  *slog.Logger
}

// NewCommandDispatcher builds the configured printer command. With an empty
// command it uses `lp` on Linux/macOS; Windows requires an explicit command
// such as SumatraPDF.
func NewCommandDispatcher(argv []string, logger *slog.Logger) (*CommandDispatcher, error) {
	cleaned := make([]string, 0, len(argv))
	for _, arg := range argv {
		if strings.TrimSpace(arg) != "" {
			cleaned = append(cleaned, arg)
		}
	}
	if len(cleaned) == 0 {
		if runtime.GOOS == "windows" {
			return nil, fmt.Errorf("print dispatch command is required on Windows")
		}
		cleaned = []string{"lp", "-d", "{printer}", "{file}"}
	}
	hasFile := false
	for _, arg := range cleaned {
		if strings.Contains(arg, "{file}") {
			hasFile = true
		}
	}
	if !hasFile {
		return nil, fmt.Errorf("print dispatch command must contain {file}")
	}
	return &CommandDispatcher{argv: cleaned, timeout: 60 * time.Second, logger: logger}, nil
}

// Print dispatches the PDF copies times.
func (d *CommandDispatcher) Print(ctx context.Context, file string, copies int, printer, paperName string) error {
	if copies <= 0 {
		copies = 1
	}
	for copyIndex := 0; copyIndex < copies; copyIndex++ {
		args := d.renderArgs(file, printer, paperName)
		runCtx, cancel := context.WithTimeout(ctx, d.timeout)
		cmd := exec.CommandContext(runCtx, args[0], args[1:]...)
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			if d.logger != nil {
				d.logger.Warn("print dispatch failed",
					slog.String("command", args[0]),
					slog.String("output", truncate(string(output), 300)),
					slog.Any("error", err))
			}
			return fmt.Errorf("printer command failed: %w: %s", err, truncate(string(output), 300))
		}
	}
	return nil
}

func (d *CommandDispatcher) renderArgs(file, printer, paperName string) []string {
	args := make([]string, 0, len(d.argv)+2)
	for _, arg := range d.argv {
		if strings.Contains(arg, "{printer}") {
			if printer == "" {
				if len(args) > 0 && args[len(args)-1] == "-d" {
					args = args[:len(args)-1]
				}
				continue
			}
			args = append(args, strings.ReplaceAll(arg, "{printer}", printer))
			continue
		}
		if strings.Contains(arg, "{paper}") {
			if paperName == "" {
				if len(args) > 0 && (args[len(args)-1] == "-o" || args[len(args)-1] == "--option") {
					args = args[:len(args)-1]
				}
				continue
			}
			args = append(args, strings.ReplaceAll(arg, "{paper}", paperName))
			continue
		}
		args = append(args, strings.ReplaceAll(arg, "{file}", file))
	}
	return args
}

// NewDispatcher selects the dispatch implementation. A configured argv command
// always wins; otherwise the native dispatcher (SumatraPDF on Windows, lp on
// Linux/macOS) is used so operators do not have to configure a command just to
// serve the print queue.
func NewDispatcher(argv []string, lister PrinterLister, logger *slog.Logger) (Dispatcher, error) {
	for _, arg := range argv {
		if strings.TrimSpace(arg) != "" {
			return NewCommandDispatcher(argv, logger)
		}
	}
	return NewNativeDispatcher(lister), nil
}

// NativeDispatcher prints a spooled PDF with no configured command:
// SumatraPDF on Windows and `lp` on Linux/macOS. Both are invoked as argv; no
// shell is involved.
type NativeDispatcher struct {
	logger     *slog.Logger
	lister     PrinterLister
	goos       string
	timeout    time.Duration
	sumatraPDF string

	pageSize   pageSizeFunc
	formLister formListerFunc
}

// NewNativeDispatcher builds the OS-native dispatcher.
func NewNativeDispatcher(lister PrinterLister) *NativeDispatcher {
	return &NativeDispatcher{
		lister: lister, goos: runtime.GOOS, timeout: 60 * time.Second,
		pageSize:   pdfPageSizeMM,
		formLister: listWindowsForms,
	}
}

// Print dispatches the PDF copies times (each copy is one native print call).
func (d *NativeDispatcher) Print(ctx context.Context, file string, copies int, printer, paperName string) error {
	if copies <= 0 {
		copies = 1
	}
	printer = strings.TrimSpace(printer)
	paperName = strings.TrimSpace(paperName)
	if printer == "" && d.lister != nil {
		printers, err := d.lister.List(ctx)
		if err == nil && len(printers) == 0 {
			return fmt.Errorf("no printer is configured on the server")
		}
	}
	settings, err := d.printSettings(ctx, file, printer, paperName)
	if err != nil {
		return err
	}
	for copyIndex := 0; copyIndex < copies; copyIndex++ {
		args := d.buildArgsWithSettings(file, printer, settings)
		binary := args[0]
		if d.goos == "windows" {
			if d.sumatraPDF == "" {
				d.sumatraPDF = resolveSumatraPDF()
			}
			if d.sumatraPDF == "" {
				return fmt.Errorf("SumatraPDF.exe was not found on the server (expected ../bin/SumatraPDF.exe, tools/SumatraPDF.exe or PATH)")
			}
			binary = d.sumatraPDF
		}
		runCtx, cancel := context.WithTimeout(ctx, d.timeout)
		cmd := exec.CommandContext(runCtx, binary, args[1:]...)
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			if d.logger != nil {
				d.logger.Warn("native print dispatch failed",
					slog.String("command", binary),
					slog.String("output", truncate(string(output), 300)),
					slog.Any("error", err))
			}
			return fmt.Errorf("printer command failed: %w: %s", err, truncate(string(output), 300))
		}
	}
	return nil
}

// printSettings returns SumatraPDF -print-settings for fan-fold impact paper.
// Passing the custom paper size directly avoids depending on a pre-created
// Windows form and prevents the driver from falling back to A4, which rotates
// the page and feeds several continuous forms per page.
func (d *NativeDispatcher) printSettings(ctx context.Context, file, printer, paperName string) (string, error) {
	if d.goos != "windows" {
		return "", nil
	}
	pageSize := d.pageSize
	if pageSize == nil {
		pageSize = pdfPageSizeMM
	}
	widthMM, heightMM, pageErr := pageSize(file)

	// An explicit paper (template default or print-time override) wins. Verify
	// it still exists so a deleted/renamed Windows form produces a clear error
	// instead of a rotated or A4-fitted job.
	if paperName != "" {
		forms, listErr := d.listForms(ctx, printer)
		if listErr != nil {
			return "", fmt.Errorf("verify print paper %q: %w", paperName, listErr)
		}
		form, ok := findForm(forms, paperName)
		if !ok {
			return "", &PaperUnavailableError{Paper: paperName, Available: forms}
		}
		portrait := true
		if pageErr == nil {
			if approxMM(form.WidthMM, widthMM) && approxMM(form.HeightMM, heightMM) {
				portrait = true
			} else if approxMM(form.WidthMM, heightMM) && approxMM(form.HeightMM, widthMM) {
				portrait = false
			}
		}
		orientation := "landscape"
		if portrait {
			orientation = "portrait"
		}
		return fmt.Sprintf("paper=%s,%s,noscale,monochrome,disable-auto-rotation", form.Name, orientation), nil
	}

	if pageErr != nil || !isImpactFormPaper(widthMM, heightMM) {
		return "", nil
	}
	// Prefer the named form the user sees in the PDF viewer. Named forms keep
	// the driver's own orientation handling and print upright; the custom-size
	// fallback normalises to portrait + landscape, which some drivers rotate.
	if forms, listErr := d.listForms(ctx, printer); listErr == nil {
		if name, portrait, ok := matchForm(forms, widthMM, heightMM); ok {
			orientation := "landscape"
			if portrait {
				orientation = "portrait"
			}
			return fmt.Sprintf("paper=%s,%s,noscale,monochrome,disable-auto-rotation", name, orientation), nil
		}
	}
	return formPaperSettings(widthMM, heightMM), nil
}

func (d *NativeDispatcher) listForms(ctx context.Context, printer string) ([]paperForm, error) {
	lister := d.formLister
	if lister == nil {
		lister = listWindowsForms
	}
	forms, err := lister(ctx)
	if err != nil {
		return nil, err
	}
	if printerForms, printerErr := listPrinterForms(ctx, printer); printerErr == nil {
		forms = mergeForms(printerForms, forms)
	}
	return forms, nil
}

// buildArgs returns argv for one copy. The first element is the command on
// Unix and a placeholder on Windows (where the resolved SumatraPDF path is
// used instead).
func (d *NativeDispatcher) buildArgs(file, printer string) []string {
	return d.buildArgsWithSettings(file, printer, "")
}

func (d *NativeDispatcher) buildArgsWithSettings(file, printer, settings string) []string {
	printer = strings.TrimSpace(printer)
	if d.goos == "windows" {
		args := []string{"SumatraPDF.exe", "-silent", "-exit-when-done"}
		if printer == "" {
			args = append(args, "-print-to-default")
		} else {
			args = append(args, "-print-to", printer)
		}
		if settings != "" {
			args = append(args, "-print-settings", settings)
		}
		return append(args, file)
	}
	args := []string{"lp"}
	if printer != "" {
		args = append(args, "-d", printer)
	}
	return append(args, file)
}

// resolveSumatraPDF looks next to the server executable first, then PATH.
func resolveSumatraPDF() string {
	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		for _, candidate := range []string{
			filepath.Join(dir, "..", "bin", "SumatraPDF.exe"),
			filepath.Join(dir, "tools", "SumatraPDF.exe"),
		} {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
		}
	}
	for _, name := range []string{"SumatraPDF.exe", "SumatraPDF"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}
