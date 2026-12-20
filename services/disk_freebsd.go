//go:build freebsd

package services

import (
	"fmt"
	"syscall"
)

func GetDiskUsage() (float64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil {
		return 0, err
	}
	if stat.Blocks == 0 {
		return 0, fmt.Errorf("/ has zero total blocks")
	}
	// Bavail accounts for blocks reserved for root, matching df.
	return clampPercent(float64(stat.Blocks-uint64(stat.Bavail)) / float64(stat.Blocks) * 100), nil
}
