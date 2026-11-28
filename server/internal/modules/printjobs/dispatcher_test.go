package printjobs

import (
	"testing"
)

func TestCommandDispatcherArgs(t *testing.T) {
	dispatcher, err := NewCommandDispatcher([]string{"lp", "-d", "{printer}", "{file}"}, nil)
	if err != nil {
		t.Fatalf("build dispatcher: %v", err)
	}
	args := dispatcher.renderArgs("/tmp/job.pdf", "Office")
	want := []string{"lp", "-d", "Office", "/tmp/job.pdf"}
	assertArgs(t, args, want)

	args = dispatcher.renderArgs("/tmp/job.pdf", "")
	want = []string{"lp", "/tmp/job.pdf"}
	assertArgs(t, args, want)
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
