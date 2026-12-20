//go:build linux

package services

import (
	"os"
	"time"
)

func GetCPUUsage() (float64, error) {
	previous, err := readLinuxCPUCounters()
	if err != nil {
		return 0, err
	}
	time.Sleep(500 * time.Millisecond)
	current, err := readLinuxCPUCounters()
	if err != nil {
		return 0, err
	}
	return cpuPercent(previous, current)
}

func readLinuxCPUCounters() (cpuCounters, error) {
	body, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuCounters{}, err
	}
	return parseProcStatCPU(string(body))
}
