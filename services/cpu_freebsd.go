//go:build freebsd

package services

import (
	"time"

	"golang.org/x/sys/unix"
)

func GetCPUUsage() (float64, error) {
	previous, err := readFreeBSDCpuTime()
	if err != nil {
		return 0, err
	}
	time.Sleep(500 * time.Millisecond)
	current, err := readFreeBSDCpuTime()
	if err != nil {
		return 0, err
	}
	return cpuPercent(previous, current)
}

func readFreeBSDCpuTime() (cpuCounters, error) {
	// Use SysctlRaw: syscall.Sysctl is string-oriented and strips a trailing
	// zero byte from this binary counter array, losing the idle counter.
	raw, err := unix.SysctlRaw("kern.cp_time")
	if err != nil {
		return cpuCounters{}, err
	}
	return decodeFreeBSDCpuTime(raw)
}
