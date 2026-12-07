//go:build !windows && !linux && !darwin

package licensekit

func platformMachineGUID() string { return "" }

func platformCPUBrand() string { return "" }
