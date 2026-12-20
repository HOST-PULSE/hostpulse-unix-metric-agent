package services

import "strings"

// MetricsEndpoint accepts either a base URL or a complete metrics endpoint
// and returns the full /api/v1/metrics/ URL. HOSTPULSE_METRICS_URL historically
// accepted both forms.
func MetricsEndpoint(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	trimmed := strings.TrimRight(raw, "/")
	if strings.HasSuffix(trimmed, "/api/v1/metrics") {
		return trimmed + "/"
	}
	return trimmed + "/api/v1/metrics/"
}
