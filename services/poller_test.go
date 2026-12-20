package services

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSendMetricsWritesReadyMarkerOn2xx(t *testing.T) {
	oldClient := APIClient
	defer func() { APIClient = oldClient }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/metrics/" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Agent-Token") != "token" || r.Header.Get("X-Agent-Type") != "metrics_agent_unix" {
			t.Errorf("unexpected agent headers: %v", r.Header)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	APIClient = srv.Client()

	ready := filepath.Join(t.TempDir(), "ready")
	t.Setenv("HOSTPULSE_READY_FILE", ready)
	payload := MetricsPayload{AgentType: "metrics_agent_unix", ServerToken: "token"}

	if !sendMetrics(srv.URL+"/api/v1/metrics/", payload) {
		t.Fatal("sendMetrics() = false, want true")
	}
	if _, err := os.Stat(ready); err != nil {
		t.Fatalf("ready marker was not written: %v", err)
	}
}

func TestSendMetricsDoesNotWriteReadyMarkerOnError(t *testing.T) {
	oldClient := APIClient
	defer func() { APIClient = oldClient }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	APIClient = srv.Client()

	ready := filepath.Join(t.TempDir(), "ready")
	t.Setenv("HOSTPULSE_READY_FILE", ready)
	payload := MetricsPayload{AgentType: "metrics_agent_unix", ServerToken: "token"}

	if sendMetrics(srv.URL+"/api/v1/metrics/", payload) {
		t.Fatal("sendMetrics() = true, want false")
	}
	if _, err := os.Stat(ready); !os.IsNotExist(err) {
		t.Fatalf("ready marker exists after a failed POST: %v", err)
	}
}

func TestSendMetricsRejectsRedirectedGet(t *testing.T) {
	oldClient := APIClient
	defer func() { APIClient = oldClient }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/metrics/" && r.Method == http.MethodPost {
			http.Redirect(w, r, "/redirected", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	APIClient = srv.Client()

	ready := filepath.Join(t.TempDir(), "ready")
	t.Setenv("HOSTPULSE_READY_FILE", ready)
	payload := MetricsPayload{AgentType: "metrics_agent_unix", ServerToken: "token"}

	if sendMetrics(srv.URL+"/api/v1/metrics/", payload) {
		t.Fatal("sendMetrics() = true after redirect changed POST to GET")
	}
	if _, err := os.Stat(ready); !os.IsNotExist(err) {
		t.Fatalf("ready marker exists after redirected GET: %v", err)
	}
}
