package services

import (
	"fmt"
	"sync"
	"time"
)

// optionalMetricsSnapshot is produced by a single background worker. Core
// CPU/RAM/disk collection and sending never wait for slow network mounts or
// optional commands such as zpool/swapinfo.
type optionalMetricsSnapshot struct {
	LoadAvg1      *float64
	LoadAvg5      *float64
	LoadAvg15     *float64
	SwapUsage     *float64
	UptimeSeconds *int64
	Disks         []DiskUsage
	ZFSPools      []ZFSPool
	ServiceChecks []ServiceCheckResult
}

var optionalMetricsState struct {
	sync.RWMutex
	snapshot optionalMetricsSnapshot
}

func collectOptionalMetrics() optionalMetricsSnapshot {
	var snapshot optionalMetricsSnapshot

	if load1, load5, load15, err := GetLoadAverage(); err == nil {
		snapshot.LoadAvg1 = &load1
		snapshot.LoadAvg5 = &load5
		snapshot.LoadAvg15 = &load15
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] load average collection failed: %v\n", err)
	}
	if uptime, err := GetUptimeSeconds(); err == nil {
		snapshot.UptimeSeconds = &uptime
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] uptime collection failed: %v\n", err)
	}
	if swap, err := GetSwapUsage(); err == nil {
		snapshot.SwapUsage = &swap
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] swap collection failed: %v\n", err)
	}
	if disks, err := GetDisks(); err == nil {
		snapshot.Disks = disks
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] disk details collection failed: %v\n", err)
	}
	if pools, err := GetZFSPools(); err == nil {
		snapshot.ZFSPools = pools
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] ZFS pool collection failed: %v\n", err)
	}
	// Service probes (systemd, rc.d, TCP, process) can be slow; they run in
	// this worker so a stalled service/command cannot delay the core POST.
	snapshot.ServiceChecks = collectServiceCheckResults()
	return snapshot
}

func storeOptionalMetrics(snapshot optionalMetricsSnapshot) {
	optionalMetricsState.Lock()
	optionalMetricsState.snapshot = snapshot
	optionalMetricsState.Unlock()
}

func currentOptionalMetrics() optionalMetricsSnapshot {
	optionalMetricsState.RLock()
	defer optionalMetricsState.RUnlock()
	return optionalMetricsState.snapshot
}

func applyOptionalMetrics(payload *MetricsPayload) {
	snapshot := currentOptionalMetrics()
	payload.LoadAvg1 = snapshot.LoadAvg1
	payload.LoadAvg5 = snapshot.LoadAvg5
	payload.LoadAvg15 = snapshot.LoadAvg15
	payload.SwapUsage = snapshot.SwapUsage
	payload.UptimeSeconds = snapshot.UptimeSeconds
	payload.Disks = snapshot.Disks
	payload.ZFSPools = snapshot.ZFSPools
	payload.ServiceChecks = snapshot.ServiceChecks
}

func startOptionalMetricsCollector(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			storeOptionalMetrics(collectOptionalMetrics())
			<-ticker.C
		}
	}()
}
