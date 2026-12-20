//go:build freebsd

package services

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

func GetLoadAverage() (float64, float64, float64, error) {
	value, err := unix.SysctlRaw("vm.loadavg")
	if err != nil {
		return 0, 0, 0, err
	}
	return decodeFreeBSDLoadAvg(value)
}

func GetUptimeSeconds() (int64, error) {
	boot, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return 0, err
	}
	now := time.Now().Unix()
	if boot.Sec <= 0 || boot.Sec >= now {
		return 0, fmt.Errorf("unexpected kern.boottime value: %d", boot.Sec)
	}
	return now - boot.Sec, nil
}

func GetSwapUsage() (float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "swapinfo", "-k").Output()
	if err != nil {
		return 0, fmt.Errorf("swapinfo -k: %w", err)
	}
	return parseFreeBSDSwapPercent(string(out))
}
