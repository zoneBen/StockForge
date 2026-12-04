package printjobs

import (
	"context"
	"strings"
	"testing"
)

func TestCommandDispatcherArgs(t *testing.T) {
	dispatcher, err := NewCommandDispatcher([]string{"lp", "-d", "{printer}", "{file}"}, nil)
	if err != nil {
		t.Fatalf("build dispatcher: %v", err)
	}
	args := dispatcher.renderArgs("/tmp/job.pdf", "Office", "")
	want := []string{"lp", "-d", "Office", "/tmp/job.pdf"}
	assertArgs(t, args, want)

	args = dispatcher.renderArgs("/tmp/job.pdf", "", "")
	want = []string{"lp", "/tmp/job.pdf"}
	assertArgs(t, args, want)

	args = dispatcher.renderArgs("/tmp/job.pdf", "Office", "241*140")
	want = []string{"lp", "-d", "Office", "/tmp/job.pdf"}
	assertArgs(t, args, want)
}

func TestCommandDispatcherPaperPlaceholder(t *testing.T) {
	dispatcher, err := NewCommandDispatcher([]string{"lp", "-o", "media={paper}", "{file}"}, nil)
	if err != nil {
		t.Fatalf("build dispatcher: %v", err)
	}
	assertArgs(t, dispatcher.renderArgs("/tmp/job.pdf", "", "241*140"),
		[]string{"lp", "-o", "media=241*140", "/tmp/job.pdf"})
	assertArgs(t, dispatcher.renderArgs("/tmp/job.pdf", "", ""),
		[]string{"lp", "/tmp/job.pdf"})
}

func TestCommandDispatcherRequiresFile(t *testing.T) {
	if _, err := NewCommandDispatcher([]string{"lp", "-d", "{printer}"}, nil); err == nil {
		t.Fatalf("command without {file} should be rejected")
	}
}

func assertArgs(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("args = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("args = %v, want %v", got, want)
		}
	}
}

func TestNativeDispatcherArgs(t *testing.T) {
	windows := &NativeDispatcher{goos: "windows"}
	assertArgs(t, windows.buildArgs("/tmp/job.pdf", ""),
		[]string{"SumatraPDF.exe", "-silent", "-exit-when-done", "-print-to-default", "/tmp/job.pdf"})
	assertArgs(t, windows.buildArgs("/tmp/job.pdf", "Office"),
		[]string{"SumatraPDF.exe", "-silent", "-exit-when-done", "-print-to", "Office", "/tmp/job.pdf"})

	unix := &NativeDispatcher{goos: "linux"}
	assertArgs(t, unix.buildArgs("/tmp/job.pdf", ""), []string{"lp", "/tmp/job.pdf"})
	assertArgs(t, unix.buildArgs("/tmp/job.pdf", "Office"), []string{"lp", "-d", "Office", "/tmp/job.pdf"})
}

func TestNewDispatcherSelectsImplementation(t *testing.T) {
	dispatcher, err := NewDispatcher(nil, nil, nil)
	if err != nil {
		t.Fatalf("build native dispatcher: %v", err)
	}
	if _, ok := dispatcher.(*NativeDispatcher); !ok {
		t.Fatalf("dispatcher = %T, want *NativeDispatcher", dispatcher)
	}

	dispatcher, err = NewDispatcher([]string{"lp", "-d", "{printer}", "{file}"}, nil, nil)
	if err != nil {
		t.Fatalf("build command dispatcher: %v", err)
	}
	if _, ok := dispatcher.(*CommandDispatcher); !ok {
		t.Fatalf("dispatcher = %T, want *CommandDispatcher", dispatcher)
	}
}

type emptyPrinterLister struct{}

func (emptyPrinterLister) List(context.Context) ([]PrinterDTO, error) {
	return []PrinterDTO{}, nil
}

func TestNativeDispatcherRejectsMissingDefaultPrinter(t *testing.T) {
	dispatcher := NewNativeDispatcher(emptyPrinterLister{})
	dispatcher.goos = "linux"
	err := dispatcher.Print(context.Background(), "/tmp/job.pdf", 1, "", "")
	if err == nil || !strings.Contains(err.Error(), "no printer is configured") {
		t.Fatalf("Print error = %v, want no-printer error", err)
	}
}
