package services

import (
	"fmt"
	"strconv"
	"strings"
)

type uint32Reader func(string) (uint32, error)

func memoryPercentFromMeminfo(text string) (float64, error) {
	var total, available uint64
	var haveTotal, haveAvailable bool
	var free, buffers, cached uint64
	var haveFree bool
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			total, haveTotal = value, true
		case "MemAvailable:":
			available, haveAvailable = value, true
		case "MemFree:":
			free, haveFree = value, true
		case "Buffers:":
			buffers = value
		case "Cached:":
			cached = value
		}
	}
	if !haveTotal || total == 0 {
		return 0, fmt.Errorf("/proc/meminfo has no usable MemTotal")
	}
	if !haveAvailable {
		if !haveFree {
			return 0, fmt.Errorf("/proc/meminfo has neither MemAvailable nor MemFree")
		}
		// Kernels older than 3.14 have no MemAvailable. Use the historical
		// conservative approximation; it is less precise but keeps CPU/disk
		// reporting alive.
		available = free + buffers + cached
	}
	if available > total {
		available = total
	}
	return clampPercent(float64(total-available) / float64(total) * 100), nil
}

func freeBSDMemoryPercent(read uint32Reader) (float64, error) {
	pageCount, err := read("vm.stats.vm.v_page_count")
	if err != nil {
		return 0, fmt.Errorf("read vm.stats.vm.v_page_count: %w", err)
	}
	freeCount, err := read("vm.stats.vm.v_free_count")
	if err != nil {
		return 0, fmt.Errorf("read vm.stats.vm.v_free_count: %w", err)
	}
	inactiveCount, err := read("vm.stats.vm.v_inactive_count")
	if err != nil {
		return 0, fmt.Errorf("read vm.stats.vm.v_inactive_count: %w", err)
	}

	// These names changed between FreeBSD 11 and 12. Both are optional for
	// the percentage: use whichever exists and keep going if neither does.
	reusable := uint64(0)
	if laundry, err := read("vm.stats.vm.v_laundry_count"); err == nil {
		reusable = uint64(laundry)
	} else if cache, err := read("vm.stats.vm.v_cache_count"); err == nil {
		reusable = uint64(cache)
	}

	if pageCount == 0 {
		return 0, fmt.Errorf("vm.stats.vm.v_page_count is zero")
	}
	available := uint64(freeCount) + uint64(inactiveCount) + reusable
	if available > uint64(pageCount) {
		available = uint64(pageCount)
	}
	return clampPercent(float64(uint64(pageCount)-available) / float64(pageCount) * 100), nil
}
