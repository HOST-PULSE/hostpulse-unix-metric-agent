package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// MetricsPayload — структура синхронизирована с Django Serializer
type MetricsPayload struct {
	AgentType     string      `json:"agent_type"`
	ServerToken   string      `json:"server_token"`
	CPUUsage      float64     `json:"cpu_usage"`
	MemUsage      float64     `json:"ram_usage"`
	DiskUsage     float64     `json:"disk_usage"`
	AgentVersion  string      `json:"agent_version,omitempty"`
	LoadAvg1      float64     `json:"load_avg1,omitempty"`
	LoadAvg5      float64     `json:"load_avg5,omitempty"`
	LoadAvg15     float64     `json:"load_avg15,omitempty"`
	SwapUsage     float64     `json:"swap_usage,omitempty"`
	UptimeSeconds int64       `json:"uptime_seconds,omitempty"`
	Disks         []DiskUsage `json:"disks,omitempty"`
	ZFSPools      []ZFSPool   `json:"zfs_pools,omitempty"`
}

func getAgentType() string {
	// Если на бэкенде жёстко зашит "metrics_agent_linux", можно вернуть его,
	// либо разделять по ОС для статистики:
	//if runtime.GOOS == "freebsd" {
	//	return "metrics_agent_freebsd"
	//}
	return "metrics_agent_unix"
}

// StartMetricsPoller запускает периодический опрос CPU, RAM и диска
func StartMetricsPoller(metricsURL string, token string, agentVersion string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	agentType := getAgentType()
	fmt.Printf(" [Воркер Metrics] Запущен (интервал: %v, тип: %s)\n", interval, agentType)

	// Первый замер сразу при старте сервиса
	collectAndSend(metricsURL, token, agentType, agentVersion)

	for range ticker.C {
		collectAndSend(metricsURL, token, agentType, agentVersion)
	}
}

func collectAndSend(url string, token string, agentType string, agentVersion string) {
	cpu, err := GetCPUUsage()
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] CPU collection failed: %v\n", err)
		return
	}
	memory, err := GetMemoryUsage()
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] RAM collection failed: %v\n", err)
		return
	}
	disk, err := GetDiskUsage()
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] disk collection failed: %v\n", err)
		return
	}

	payload := MetricsPayload{
		AgentType:    agentType,
		ServerToken:  token,
		CPUUsage:     cpu,
		MemUsage:     memory,
		DiskUsage:    disk,
		AgentVersion: agentVersion,
	}

	// Optional telemetry must never block the core CPU/RAM/disk POST.
	if load1, load5, load15, err := GetLoadAverage(); err == nil {
		payload.LoadAvg1 = load1
		payload.LoadAvg5 = load5
		payload.LoadAvg15 = load15
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] load average collection failed: %v\n", err)
	}
	if uptime, err := GetUptimeSeconds(); err == nil {
		payload.UptimeSeconds = uptime
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] uptime collection failed: %v\n", err)
	}
	if swap, err := GetSwapUsage(); err == nil {
		payload.SwapUsage = swap
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] swap collection failed: %v\n", err)
	}
	if disks, err := GetDisks(); err == nil {
		payload.Disks = disks
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] disk details collection failed: %v\n", err)
	}
	if pools, err := GetZFSPools(); err == nil {
		payload.ZFSPools = pools
	} else {
		fmt.Printf(" [⚠️ METRICS WARNING] ZFS pool collection failed: %v\n", err)
	}

	fmt.Printf(" [📊 МЕТРИКИ] CPU: %.1f%% | RAM: %.1f%% | DISK: %.1f%%\n",
		payload.CPUUsage, payload.MemUsage, payload.DiskUsage)

	go sendMetrics(url, payload)
}

func sendMetrics(url string, payload MetricsPayload) bool {
	jsonData, err := json.Marshal(payload)
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] Ошибка сериализации JSON: %v\n", err)
		return false
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] Ошибка создания запроса: %v\n", err)
		return false
	}

	req.Header.Set("X-Agent-Token", payload.ServerToken)
	req.Header.Set("X-Agent-Type", payload.AgentType)
	req.Header.Set("Content-Type", "application/json")

	// Отправляем через EdgeRouter с индивидуальным таймаутом 5 сек
	resp, err := DoRequest(req, 5*time.Second)
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] Сбой отправки: %v\n", err)
		return false
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	// Go changes POST to GET on 301/302/303 redirects. A 200 from the
	// redirected GET is not evidence that the metrics POST was accepted.
	if resp.Request == nil || resp.Request.Method != http.MethodPost {
		fmt.Printf(" [⚠️ METRICS WARNING] Метрики были перенаправлены не POST-запросом\n")
		return false
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		fmt.Printf(" [⚠️ METRICS WARNING] Сервер вернул статус: %d\n", resp.StatusCode)
		return false
	}

	markReadyFile()
	return true
}

func markReadyFile() {
	path := os.Getenv("HOSTPULSE_READY_FILE")
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err == nil {
		return
	}
	if err := os.WriteFile(path, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0600); err != nil {
		fmt.Printf(" [⚠️ METRICS WARNING] Не удалось записать ready-маркер %s: %v\n", path, err)
	}
}
