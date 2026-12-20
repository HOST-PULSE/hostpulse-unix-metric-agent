package services

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestServiceChecksEndpointFromBaseAndMetricsURL(t *testing.T) {
	cases := map[string]string{
		"https://hostpulse.example":                 "https://hostpulse.example/api/v1/agent/service-checks/",
		"https://hostpulse.example/":                "https://hostpulse.example/api/v1/agent/service-checks/",
		"https://hostpulse.example/api/v1/metrics/": "https://hostpulse.example/api/v1/agent/service-checks/",
	}
	for input, want := range cases {
		if got := ServiceChecksEndpoint(input); got != want {
			t.Errorf("ServiceChecksEndpoint(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestFetchServiceChecksUsesTokenAndDecodes(t *testing.T) {
	oldClient := APIClient
	defer func() { APIClient = oldClient }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("X-Agent-Token") != "agent-token" {
			t.Errorf("unexpected request: %s token=%q", r.Method, r.Header.Get("X-Agent-Token"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"service_checks":[{"id":7,"name":"Nginx","kind":"systemd","target":"nginx","timeout_seconds":4}]}`))
	}))
	defer srv.Close()
	APIClient = srv.Client()

	got, err := fetchServiceChecks(srv.URL+"/api/v1/agent/service-checks/", "agent-token")
	if err != nil {
		t.Fatalf("fetchServiceChecks() error = %v", err)
	}
	if len(got) != 1 || got[0].ID != 7 || got[0].Kind != "systemd" || got[0].Target != "nginx" || got[0].TimeoutSeconds != 4 {
		t.Fatalf("fetchServiceChecks() = %#v", got)
	}
}

func TestFetchServiceChecksRejectsNon2xx(t *testing.T) {
	oldClient := APIClient
	defer func() { APIClient = oldClient }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	APIClient = srv.Client()

	if _, err := fetchServiceChecks(srv.URL, "token"); err == nil {
		t.Fatal("fetchServiceChecks() error = nil for HTTP 403")
	}
}

func TestProbeServiceCheckTCPStoppedAndRunning(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	ok, ms, errMsg := ProbeServiceCheck("tcp", addr, time.Second)
	if !ok || errMsg != "" || ms < 0 {
		t.Fatalf("TCP probe on listener = ok=%v ms=%d err=%q", ok, ms, errMsg)
	}
	listener.Close()

	ok, _, errMsg = ProbeServiceCheck("tcp", addr, 200*time.Millisecond)
	if ok || errMsg == "" {
		t.Fatalf("TCP probe on closed port = ok=%v err=%q", ok, errMsg)
	}
}

func TestParseTCPTargetAcceptsPortOnly(t *testing.T) {
	host, port, err := parseTCPTarget("5432")
	if err != nil || host != "127.0.0.1" || port != "5432" {
		t.Fatalf("parseTCPTarget(5432) = %q %q %v", host, port, err)
	}
	if _, _, err := parseTCPTarget("not-a-port"); err == nil {
		t.Fatal("parseTCPTarget(not-a-port) error = nil")
	}
}

func writeFakeBinary(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestProbeSystemdUsesExitCode(t *testing.T) {
	dir := t.TempDir()
	writeFakeBinary(t, dir, "systemctl", `if [ "$3" = "nginx" ]; then exit 0; else exit 3; fi`)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	ok, _, errMsg := ProbeServiceCheck("systemd", "nginx", time.Second)
	if !ok || errMsg != "" {
		t.Fatalf("systemd nginx probe = ok=%v err=%q", ok, errMsg)
	}
	ok, _, errMsg = ProbeServiceCheck("systemd", "postgres", time.Second)
	if ok || errMsg == "" {
		t.Fatalf("systemd postgres probe = ok=%v err=%q", ok, errMsg)
	}
}

func TestProbeProcessUsesPgrep(t *testing.T) {
	dir := t.TempDir()
	writeFakeBinary(t, dir, "pgrep", `[ "$2" = "postgres" ]`)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	ok, _, errMsg := ProbeServiceCheck("process", "postgres", time.Second)
	if !ok || errMsg != "" {
		t.Fatalf("process postgres probe = ok=%v err=%q", ok, errMsg)
	}
	ok, _, _ = ProbeServiceCheck("process", "missing", time.Second)
	if ok {
		t.Fatal("process missing probe ok = true")
	}
}

func TestProbeUsesBoundedOutputAndWaitDelay(t *testing.T) {
	dir := t.TempDir()
	writeFakeBinary(t, dir, "service", `echo inactive; sleep 2 & wait`)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	started := time.Now()

	ok, _, errMsg := ProbeServiceCheck("rc", "demo", 100*time.Millisecond)

	elapsed := time.Since(started)
	if ok || !strings.Contains(errMsg, "timeout") {
		t.Fatalf("rc probe = ok=%v err=%q, want timeout failure", ok, errMsg)
	}
	if elapsed > 1800*time.Millisecond {
		t.Fatalf("rc probe took %s, want WaitDelay/bounded completion", elapsed)
	}
	if len(errMsg) > 500 {
		t.Fatalf("errMsg length = %d, want bounded error", len(errMsg))
	}
}

func TestProbeIncludesBoundedCommandOutputOnNonzero(t *testing.T) {
	dir := t.TempDir()
	writeFakeBinary(t, dir, "service", `echo inactive; exit 3`)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	ok, _, errMsg := ProbeServiceCheck("rc", "demo", time.Second)

	if ok || !strings.Contains(errMsg, "inactive") {
		t.Fatalf("rc probe = ok=%v err=%q, want inactive failure", ok, errMsg)
	}
}

func TestLimitedBufferCapsOutput(t *testing.T) {
	var buffer limitedBuffer
	buffer.limit = 4

	n, err := buffer.Write([]byte("abcdef"))

	if err != nil || n != 6 {
		t.Fatalf("Write() = %d, %v", n, err)
	}
	if buffer.String() != "abcd" {
		t.Fatalf("limitedBuffer = %q, want abcd", buffer.String())
	}
}

func TestMetricsPayloadMarshalsServiceCheckResults(t *testing.T) {
	payload := MetricsPayload{ServiceChecks: []ServiceCheckResult{
		{ID: 7, OK: false, Error: "inactive", ResponseMs: 15},
	}}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["service_checks"]; !ok {
		t.Fatalf("payload missing service_checks: %s", body)
	}
}

func TestAgentReportsOSFamily(t *testing.T) {
	if got := getOSFamily(); got != runtime.GOOS {
		t.Fatalf("getOSFamily() = %q, want %q", got, runtime.GOOS)
	}
}

func TestServiceCheckIntervalAndForceScheduling(t *testing.T) {
	serviceCheckRuntime.Lock()
	serviceCheckRuntime.lastRun = map[int]time.Time{}
	serviceCheckRuntime.lastForce = map[int]int64{}
	serviceCheckRuntime.lastResults = map[int]ServiceCheckResult{}
	serviceCheckRuntime.Unlock()
	defer func() {
		storeServiceCheckConfigs(nil)
		serviceCheckRuntime.Lock()
		serviceCheckRuntime.lastRun = map[int]time.Time{}
		serviceCheckRuntime.lastForce = map[int]int64{}
		serviceCheckRuntime.lastResults = map[int]ServiceCheckResult{}
		serviceCheckRuntime.Unlock()
	}()

	storeServiceCheckConfigs([]ServiceCheckConfig{{
		ID: 77, Kind: "unknown", Target: "x", TimeoutSeconds: 1, IntervalSeconds: 60,
	}})
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	first := collectServiceCheckResultsAt(now)
	if len(first) != 1 {
		t.Fatalf("first run results = %d, want 1", len(first))
	}
	firstSample := first[0].SampleID
	inside := collectServiceCheckResultsAt(now.Add(30 * time.Second))
	if len(inside) != 1 || inside[0].SampleID != firstSample {
		t.Fatalf("latest result inside interval was not re-delivered")
	}
	due := collectServiceCheckResultsAt(now.Add(61 * time.Second))
	if len(due) != 1 || due[0].SampleID == firstSample {
		t.Fatalf("results at interval = %#v, want new sample", due)
	}

	configs := currentServiceCheckConfigs()
	configs[0].RunRequestedAt = 1700000000
	storeServiceCheckConfigs(configs)
	forced := collectServiceCheckResultsAt(now.Add(62 * time.Second))
	if len(forced) != 1 || forced[0].SampleID == due[0].SampleID {
		t.Fatalf("forced run results = %#v, want new sample", forced)
	}
	again := collectServiceCheckResultsAt(now.Add(63 * time.Second))
	if len(again) != 1 || again[0].SampleID != forced[0].SampleID {
		t.Fatalf("forced result was not re-delivered for idempotent ack: %#v", again)
	}
}
