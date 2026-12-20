//go:build freebsd

package services

import (
	"sort"

	"golang.org/x/sys/unix"
)

func freeBSDStatfs() ([]unix.Statfs_t, error) {
	count, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	for {
		buf := make([]unix.Statfs_t, count+8)
		got, err := unix.Getfsstat(buf, unix.MNT_NOWAIT)
		if err != nil {
			return nil, err
		}
		if got < len(buf) {
			return buf[:got], nil
		}
		count = got
	}
}

func GetDisks() ([]DiskUsage, error) {
	stats, err := freeBSDStatfs()
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	disks := make([]DiskUsage, 0)
	for _, stat := range stats {
		fstype := cString(stat.Fstypename[:])
		mountpoint := cString(stat.Mntonname[:])
		if shouldSkipFilesystem(fstype) || mountpoint == "" || seen[mountpoint] {
			continue
		}
		if stat.Bavail < 0 || stat.Ffree < 0 {
			continue
		}
		usage, ok := diskUsageFromStat(
			cString(stat.Mntfromname[:]),
			mountpoint,
			fstype,
			stat.Blocks,
			uint64(stat.Bavail),
			stat.Files,
			uint64(stat.Ffree),
			stat.Bsize,
			stat.Flags&unix.MNT_RDONLY != 0,
		)
		if !ok {
			continue
		}
		seen[mountpoint] = true
		disks = append(disks, usage)
	}

	sort.Slice(disks, func(i, j int) bool {
		return disks[i].Mountpoint < disks[j].Mountpoint
	})
	return disks, nil
}
