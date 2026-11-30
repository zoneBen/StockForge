// Package restart re-executes the server process after an in-app restore.
//
// Service managers (systemd/NSSM) already restart a managed process, so the
// server only exits there. Portable/manual installs have no supervisor, so a
// fresh child process is started before the current one exits.
package restart

import (
	"fmt"
	"os"
	"os/exec"
)

// Self restarts the current binary with the same arguments.
func Self() {
	if managed() {
		os.Exit(0)
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "restart: resolve executable:", err)
		os.Exit(1)
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = os.Environ()
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "restart: start child:", err)
		os.Exit(1)
	}
	os.Exit(0)
}
