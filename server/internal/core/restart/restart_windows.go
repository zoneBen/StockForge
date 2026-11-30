//go:build windows

package restart

import "golang.org/x/sys/windows/svc"

func managed() bool {
	inService, err := svc.IsWindowsService()
	return err == nil && inService
}
