//go:build !linux && !freebsd

package services

import "fmt"

var errUnsupportedPlatform = fmt.Errorf("host metrics are supported only on Linux and FreeBSD")

func GetCPUUsage() (float64, error)    { return 0, errUnsupportedPlatform }
func GetMemoryUsage() (float64, error) { return 0, errUnsupportedPlatform }
func GetDiskUsage() (float64, error)   { return 0, errUnsupportedPlatform }
