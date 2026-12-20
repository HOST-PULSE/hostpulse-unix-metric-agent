package services

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

const bytesInGiB = 1024 * 1024 * 1024

type DiskUsage struct {
	Device           string   `json:"device"`
	Mountpoint       string   `json:"mountpoint"`
	Fstype           string   `json:"fstype"`
	TotalGB          float64  `json:"total_gb"`
	UsedGB           float64  `json:"used_gb"`
	FreeGB           float64  `json:"free_gb"`
	UsedPercent      float64  `json:"used_percent"`
	InodeUsedPercent *float64 `json:"inode_used_percent,omitempty"`
	ReadOnly         bool     `json:"read_only"`
}

type ZFSPool struct {
	Name        string  `json:"name"`
	Health      string  `json:"health"`
	TotalGB     float64 `json:"total_gb"`
	UsedGB      float64 `json:"used_gb"`
	FreeGB      float64 `json:"free_gb"`
	UsedPercent float64 `json:"used_percent"`
}

type mountEntry struct {
	Device     string
	Mountpoint string
	Fstype     string
	ReadOnly   bool
}

var pseudoFilesystems = map[string]bool{
	"autofs": true, "binfmt_misc": true, "bpf": true, "cgroup": true, "cgroup2": true,
	"configfs": true, "debugfs": true, "devfs": true, "devpts": true, "devtmpfs": true,
	"efivarfs": true, "fdescfs": true, "fusectl": true, "hugetlbfs": true, "linprocfs": true,
	"linsysfs": true, "mqueue": true, "nfsd": true, "nsfs": true, "nullfs": true,
	"proc": true, "procfs": true, "pstore": true, "ramfs": true, "rpc_pipefs": true,
	"securityfs": true, "sysfs": true, "tmpfs": true, "tracefs": true,
}

var networkFilesystems = map[string]bool{
	"9p": true, "afs": true, "ceph": true, "cifs": true, "davfs": true,
	"davfs2": true, "glusterfs": true, "nfs": true, "nfs4": true,
	"prlfs": true, "smb3": true, "smbfs": true, "sshfs": true, "vboxsf": true,
}

func isPseudoFilesystem(fstype string) bool {
	return pseudoFilesystems[strings.ToLower(fstype)]
}

func shouldSkipFilesystem(fstype string) bool {
	normalized := strings.ToLower(fstype)
	return pseudoFilesystems[normalized] ||
		networkFilesystems[normalized] ||
		strings.HasPrefix(normalized, "fuse.")
}

func unescapeMountField(value string) string {
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+3 < len(value) {
			if decoded, err := strconv.ParseUint(value[i+1:i+4], 8, 8); err == nil {
				out.WriteByte(byte(decoded))
				i += 3
				continue
			}
		}
		out.WriteByte(value[i])
	}
	return out.String()
}

func parseLinuxMounts(data string) []mountEntry {
	seen := make(map[string]bool)
	var mounts []mountEntry
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		device := unescapeMountField(fields[0])
		mountpoint := unescapeMountField(fields[1])
		fstype := fields[2]
		if shouldSkipFilesystem(fstype) || seen[mountpoint] {
			continue
		}
		seen[mountpoint] = true
		readOnly := false
		for _, option := range strings.Split(fields[3], ",") {
			if option == "ro" {
				readOnly = true
			}
		}
		mounts = append(mounts, mountEntry{
			Device:     device,
			Mountpoint: mountpoint,
			Fstype:     fstype,
			ReadOnly:   readOnly,
		})
	}
	sort.Slice(mounts, func(i, j int) bool {
		return mounts[i].Mountpoint < mounts[j].Mountpoint
	})
	return mounts
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func diskUsageFromStat(
	device, mountpoint, fstype string,
	blocks, bavail, files, ffree, blockSize uint64,
	readOnly bool,
) (DiskUsage, bool) {
	if blocks == 0 || blockSize == 0 {
		return DiskUsage{}, false
	}
	if bavail > blocks {
		bavail = blocks
	}
	totalBytes := float64(blocks) * float64(blockSize)
	freeBytes := float64(bavail) * float64(blockSize)
	usedBytes := totalBytes - freeBytes

	var inodeUsedPercent *float64
	if files > 0 {
		if ffree > files {
			ffree = files
		}
		value := round2(clampPercent(float64(files-ffree) / float64(files) * 100))
		inodeUsedPercent = &value
	}

	return DiskUsage{
		Device:           device,
		Mountpoint:       mountpoint,
		Fstype:           fstype,
		TotalGB:          round2(totalBytes / bytesInGiB),
		UsedGB:           round2(usedBytes / bytesInGiB),
		FreeGB:           round2(freeBytes / bytesInGiB),
		UsedPercent:      round2(clampPercent(usedBytes / totalBytes * 100)),
		InodeUsedPercent: inodeUsedPercent,
		ReadOnly:         readOnly,
	}, true
}

func parseLoadAvg(value string) (float64, float64, float64, error) {
	fields := strings.Fields(strings.Trim(strings.TrimSpace(value), "{}"))
	if len(fields) < 3 {
		return 0, 0, 0, fmt.Errorf("load average needs three values, got %q", value)
	}
	parsed := make([]float64, 3)
	for i := 0; i < 3; i++ {
		number, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("invalid load average value %q: %w", fields[i], err)
		}
		parsed[i] = number
	}
	return parsed[0], parsed[1], parsed[2], nil
}

func decodeFreeBSDLoadAvg(raw []byte) (float64, float64, float64, error) {
	// FreeBSD vm.loadavg is struct loadavg:
	//   fixpt_t ldavg[3]; long fscale;
	// On 64-bit targets (amd64/arm64) this is 24 bytes: 3 * uint32,
	// 4 padding bytes, then uint64 fscale. FSHIFT is 11 (fscale is usually 2048).
	if len(raw) != 24 {
		return 0, 0, 0, fmt.Errorf("unexpected vm.loadavg size: %d, want 24", len(raw))
	}
	scale := binary.LittleEndian.Uint64(raw[16:24])
	if scale == 0 {
		return 0, 0, 0, fmt.Errorf("vm.loadavg fscale is zero")
	}
	one := float64(binary.LittleEndian.Uint32(raw[0:4])) / float64(scale)
	five := float64(binary.LittleEndian.Uint32(raw[4:8])) / float64(scale)
	fifteen := float64(binary.LittleEndian.Uint32(raw[8:12])) / float64(scale)
	return one, five, fifteen, nil
}

func parseUptimeSeconds(value string) (int64, error) {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return 0, fmt.Errorf("uptime payload is empty")
	}
	seconds, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || seconds < 0 {
		return 0, fmt.Errorf("invalid uptime value %q", fields[0])
	}
	return int64(seconds), nil
}

func parseSwapPercent(value string) (float64, error) {
	var totalKB, freeKB float64
	var haveTotal, haveFree bool
	for _, line := range strings.Split(value, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		number, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "SwapTotal:":
			totalKB, haveTotal = number, true
		case "SwapFree:":
			freeKB, haveFree = number, true
		}
	}
	if !haveTotal || !haveFree {
		return 0, fmt.Errorf("SwapTotal/SwapFree counters not found")
	}
	if totalKB <= 0 {
		return 0, nil
	}
	return round2(clampPercent((totalKB - freeKB) / totalKB * 100)), nil
}

func parseFreeBSDSwapPercent(value string) (float64, error) {
	var totalKB, usedKB float64
	for _, line := range strings.Split(value, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] == "Device" {
			continue
		}
		total, totalErr := strconv.ParseFloat(fields[1], 64)
		used, usedErr := strconv.ParseFloat(fields[2], 64)
		if totalErr != nil || usedErr != nil {
			continue
		}
		totalKB += total
		usedKB += used
	}
	if totalKB <= 0 {
		return 0, nil
	}
	return round2(clampPercent(usedKB / totalKB * 100)), nil
}

func parseZFSPools(value string) []ZFSPool {
	var pools []ZFSPool
	for _, line := range strings.Split(value, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] == "NAME" {
			continue
		}
		size, sizeErr := strconv.ParseUint(fields[1], 10, 64)
		alloc, allocErr := strconv.ParseUint(fields[2], 10, 64)
		free, freeErr := strconv.ParseUint(fields[3], 10, 64)
		if sizeErr != nil || allocErr != nil || freeErr != nil || size == 0 {
			continue
		}
		pools = append(pools, ZFSPool{
			Name:        fields[0],
			Health:      fields[4],
			TotalGB:     round2(float64(size) / bytesInGiB),
			UsedGB:      round2(float64(alloc) / bytesInGiB),
			FreeGB:      round2(float64(free) / bytesInGiB),
			UsedPercent: round2(clampPercent(float64(alloc) / float64(size) * 100)),
		})
	}
	return pools
}

func cString(value []byte) string {
	for i, b := range value {
		if b == 0 {
			return string(value[:i])
		}
	}
	return string(value)
}
