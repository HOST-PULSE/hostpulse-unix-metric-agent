package services

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
