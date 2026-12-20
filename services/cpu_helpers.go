package services

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type cpuCounters struct {
	total uint64
	idle  uint64
}

func cpuPercent(prev, cur cpuCounters) (float64, error) {
	if cur.total < prev.total || cur.idle < prev.idle {
		return 0, errors.New("cpu counters reset")
	}
	totalDelta := cur.total - prev.total
	if totalDelta == 0 {
		return 0, errors.New("zero cpu counter delta")
	}
	idleDelta := cur.idle - prev.idle
	if idleDelta > totalDelta {
		return 0, errors.New("idle cpu counter delta exceeds total delta")
	}
	return clampPercent((1 - float64(idleDelta)/float64(totalDelta)) * 100), nil
}

func clampPercent(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return math.Round(value*100) / 100
}

func parseProcStatCPU(text string) (cpuCounters, error) {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "cpu" {
			continue
		}
		if len(fields) < 5 {
			return cpuCounters{}, fmt.Errorf("malformed /proc/stat cpu line")
		}
		var total, idle uint64
		// Guest time is already included in user/nice and must not be added
		// a second time. Fields 1..8 are user..steal.
		limit := len(fields[1:])
		if limit > 8 {
			limit = 8
		}
		for i, field := range fields[1 : 1+limit] {
			value, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return cpuCounters{}, fmt.Errorf("parse /proc/stat cpu field: %w", err)
			}
			total += value
			if i == 3 {
				idle = value
			}
		}
		if total == 0 {
			return cpuCounters{}, fmt.Errorf("empty /proc/stat cpu counters")
		}
		return cpuCounters{total: total, idle: idle}, nil
	}
	return cpuCounters{}, fmt.Errorf("/proc/stat has no aggregate cpu line")
}

func decodeFreeBSDCpuTime(raw []byte) (cpuCounters, error) {
	// kern.cp_time is a five-element array of 64-bit longs on supported
	// 64-bit FreeBSD targets: user, nice, sys, intr, idle.
	if len(raw) != 5*8 {
		return cpuCounters{}, fmt.Errorf("kern.cp_time has %d bytes, want 40", len(raw))
	}
	var total, idle uint64
	for i := 0; i < 5; i++ {
		value := binary.LittleEndian.Uint64(raw[i*8:])
		total += value
		if i == 4 {
			idle = value
		}
	}
	if total == 0 {
		return cpuCounters{}, fmt.Errorf("kern.cp_time counters are empty")
	}
	return cpuCounters{total: total, idle: idle}, nil
}
