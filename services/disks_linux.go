//go:build linux

package services

import (
	"os"
	"sort"
	"syscall"
)

func GetDisks() ([]DiskUsage, error) {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return nil, err
	}

	disks := make([]DiskUsage, 0)
	for _, entry := range parseLinuxMounts(string(data)) {
		var stat syscall.Statfs_t
		if err := syscall.Statfs(entry.Mountpoint, &stat); err != nil {
			continue
		}
		if stat.Bsize <= 0 {
			continue
		}
		usage, ok := diskUsageFromStat(
			entry.Device,
			entry.Mountpoint,
			entry.Fstype,
			stat.Blocks,
			stat.Bavail,
			stat.Files,
			stat.Ffree,
			uint64(stat.Bsize),
			entry.ReadOnly,
		)
		if ok {
			disks = append(disks, usage)
		}
	}

	sort.Slice(disks, func(i, j int) bool {
		return disks[i].Mountpoint < disks[j].Mountpoint
	})
	return disks, nil
}
