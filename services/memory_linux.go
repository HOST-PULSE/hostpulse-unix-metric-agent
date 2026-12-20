//go:build linux

package services

import "os"

func GetMemoryUsage() (float64, error) {
	body, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	return memoryPercentFromMeminfo(string(body))
}
