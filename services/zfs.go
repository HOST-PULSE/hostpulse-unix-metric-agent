package services

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

func zpoolPath() string {
	if path, err := exec.LookPath("zpool"); err == nil {
		return path
	}
	for _, path := range []string{"/sbin/zpool", "/usr/sbin/zpool"} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func GetZFSPools() ([]ZFSPool, error) {
	path := zpoolPath()
	if path == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(
		ctx, path, "list", "-H", "-p", "-o", "name,size,alloc,free,health",
	).Output()
	if err != nil {
		return nil, fmt.Errorf("zpool list: %w", err)
	}
	return parseZFSPools(string(out)), nil
}
