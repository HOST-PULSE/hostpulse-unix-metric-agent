//go:build freebsd

package services

import "syscall"

func GetMemoryUsage() (float64, error) {
	return freeBSDMemoryPercent(syscall.SysctlUint32)
}
