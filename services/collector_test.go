package services

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestCPUPercentUsesDelta(t *testing.T) {
	got, err := cpuPercent(cpuCounters{total: 1000, idle: 850}, cpuCounters{total: 2000, idle: 1700})
	if err != nil {
		t.Fatalf("cpuPercent() error = %v", err)
	}
	if got != 15.0 {
		t.Fatalf("cpuPercent() = %v, want 15.0", got)
	}
}

func TestCPUCounterReset(t *testing.T) {
	if _, err := cpuPercent(cpuCounters{total: 2000, idle: 1700}, cpuCounters{total: 1000, idle: 850}); err == nil {
		t.Fatal("cpuPercent() error = nil, want an error for counter reset")
	}
}

func TestParseProcStatCPU(t *testing.T) {
	got, err := parseProcStatCPU("cpu  100 0 50 850 10 0 0 0 0 0\ncpu0 1 2 3 4\n")
	if err != nil {
		t.Fatalf("parseProcStatCPU() error = %v", err)
	}
	if got != (cpuCounters{total: 1010, idle: 850}) {
		t.Fatalf("parseProcStatCPU() = %#v, want total=1010 idle=850", got)
	}
}

func TestParseProcStatCPUExcludesGuestFields(t *testing.T) {
	got, err := parseProcStatCPU("cpu  100 0 50 850 0 0 0 0 30 40 0\n")
	if err != nil {
		t.Fatalf("parseProcStatCPU() error = %v", err)
	}
	if got != (cpuCounters{total: 1000, idle: 850}) {
		t.Fatalf("parseProcStatCPU() = %#v, want guest/guest_nice excluded", got)
	}
}

func TestDecodeFreeBSDCpuTimeKeepsTrailingZeroByte(t *testing.T) {
	raw := make([]byte, 5*8)
	for i, value := range []uint64{10, 0, 5, 0, 85} {
		binary.LittleEndian.PutUint64(raw[i*8:], value)
	}
	if raw[len(raw)-1] != 0 {
		t.Fatal("test fixture must end with a zero byte")
	}
	got, err := decodeFreeBSDCpuTime(raw)
	if err != nil {
		t.Fatalf("decodeFreeBSDCpuTime() error = %v", err)
	}
	if got.total != 100 || got.idle != 85 {
		t.Fatalf("decodeFreeBSDCpuTime() = %#v, want total=100 idle=85", got)
	}
}

func TestFreeBSDPageUsageUsesLaundry(t *testing.T) {
	sys := map[string]uint32{
		"vm.stats.vm.v_page_count":     1000,
		"vm.stats.vm.v_free_count":     200,
		"vm.stats.vm.v_inactive_count": 100,
		"vm.stats.vm.v_laundry_count":  100,
	}
	got, err := freeBSDMemoryPercent(fakeUint32Reader(sys))
	if err != nil {
		t.Fatalf("freeBSDMemoryPercent() error = %v", err)
	}
	if got != 60.0 {
		t.Fatalf("freeBSDMemoryPercent() = %v, want 60.0", got)
	}
}

func TestFreeBSDPageUsageFallsBackToCache(t *testing.T) {
	sys := map[string]uint32{
		"vm.stats.vm.v_page_count":     1000,
		"vm.stats.vm.v_free_count":     200,
		"vm.stats.vm.v_inactive_count": 100,
		"vm.stats.vm.v_cache_count":    100,
	}
	got, err := freeBSDMemoryPercent(fakeUint32Reader(sys))
	if err != nil {
		t.Fatalf("freeBSDMemoryPercent() error = %v", err)
	}
	if got != 60.0 {
		t.Fatalf("freeBSDMemoryPercent() = %v, want 60.0", got)
	}

	delete(sys, "vm.stats.vm.v_cache_count")
	got, err = freeBSDMemoryPercent(fakeUint32Reader(sys))
	if err != nil {
		t.Fatalf("freeBSDMemoryPercent() without optional counters error = %v", err)
	}
	if got != 70.0 {
		t.Fatalf("freeBSDMemoryPercent() without optional counters = %v, want 70.0", got)
	}
}

func TestMemoryPercentFromMeminfo(t *testing.T) {
	got, err := memoryPercentFromMeminfo("MemTotal: 1000 kB\nMemAvailable: 400 kB\n")
	if err != nil {
		t.Fatalf("memoryPercentFromMeminfo() error = %v", err)
	}
	if got != 60.0 {
		t.Fatalf("memoryPercentFromMeminfo() = %v, want 60.0", got)
	}
}

func TestMemoryPercentFallsBackWithoutMemAvailable(t *testing.T) {
	got, err := memoryPercentFromMeminfo(
		"MemTotal: 1000 kB\nMemFree: 200 kB\nBuffers: 50 kB\nCached: 150 kB\n",
	)
	if err != nil {
		t.Fatalf("memoryPercentFromMeminfo() error = %v", err)
	}
	if got != 60.0 {
		t.Fatalf("memoryPercentFromMeminfo() = %v, want 60.0", got)
	}
}

func TestMetricsEndpointNormalizesBaseAndFullURL(t *testing.T) {
	cases := map[string]string{
		"https://hostpulse.example":                 "https://hostpulse.example/api/v1/metrics/",
		"https://hostpulse.example/":                "https://hostpulse.example/api/v1/metrics/",
		"https://hostpulse.example/api/v1/metrics/": "https://hostpulse.example/api/v1/metrics/",
		"https://hostpulse.example/api/v1/metrics":  "https://hostpulse.example/api/v1/metrics/",
		"hostpulse.example":                         "https://hostpulse.example/api/v1/metrics/",
	}
	for input, want := range cases {
		if got := MetricsEndpoint(input); got != want {
			t.Errorf("MetricsEndpoint(%q) = %q, want %q", input, got, want)
		}
	}
}

func fakeUint32Reader(values map[string]uint32) func(string) (uint32, error) {
	return func(name string) (uint32, error) {
		value, ok := values[name]
		if !ok {
			return 0, errors.New("sysctl not found: " + name)
		}
		return value, nil
	}
}
