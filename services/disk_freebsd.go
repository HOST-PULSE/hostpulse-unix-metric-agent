package services

import "syscall"

func GetDiskUsage() float64 {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil {
		return 0.0
	}

	allBlocks := float64(stat.Blocks)
	availBlocks := float64(stat.Bavail)

	if allBlocks == 0 {
		return 0.0
	}
	return ((allBlocks - availBlocks) / allBlocks) * 100.0
}
