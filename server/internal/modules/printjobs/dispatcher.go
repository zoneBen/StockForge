package printjobs

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Dispatcher sends a spooled PDF to a printer. Implementations must not use a
// shell; arguments are passed as argv.
type Dispatcher interface {
	Print(ctx context.Context, file string, copies int, printer string) error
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
func (d *CommandDispatcher) Print(ctx context.Context, file string, copies int, printer string) error {
	if copies <= 0 {
		copies = 1
	}
	for copyIndex := 0; copyIndex < copies; copyIndex++ {
		args := d.renderArgs(file, printer)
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

func (d *CommandDispatcher) renderArgs(file, printer string) []string {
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
		args = append(args, strings.ReplaceAll(arg, "{file}", file))
	}
	return args
}
