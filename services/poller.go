package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	//"runtime"
	"time"
)

// MetricsPayload — структура синхронизирована с Django Serializer
type MetricsPayload struct {
	AgentType   string  `json:"agent_type"`
	ServerToken string  `json:"server_token"`
	CPUUsage    float64 `json:"cpu_usage"`
	MemUsage    float64 `json:"ram_usage"`
	DiskUsage   float64 `json:"disk_usage"`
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
func StartMetricsPoller(metricsURL string, token string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	agentType := getAgentType()
	fmt.Printf(" [Воркер Metrics] Запущен (интервал: %v, тип: %s)\n", interval, agentType)

	// Первый замер сразу при старте сервиса
	collectAndSend(metricsURL, token, agentType)

	for range ticker.C {
		collectAndSend(metricsURL, token, agentType)
	}
}

func collectAndSend(url string, token string, agentType string) {
	payload := MetricsPayload{
		AgentType:   agentType,
		ServerToken: token,
		CPUUsage:    GetCPUUsage(),
		MemUsage:    GetMemoryUsage(),
		DiskUsage:   GetDiskUsage(),
	}

	fmt.Printf(" [📊 МЕТРИКИ] CPU: %.1f%% | RAM: %.1f%% | DISK: %.1f%%\n",
		payload.CPUUsage, payload.MemUsage, payload.DiskUsage)

	go sendMetrics(url, payload)
}

func sendMetrics(url string, payload MetricsPayload) {
	jsonData, err := json.Marshal(payload)
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] Ошибка сериализации JSON: %v\n", err)
		return
	}

	req, err := http.NewRequest("POST", url + 'api/v1/metrics/', bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] Ошибка создания запроса: %v\n", err)
		return
	}

	req.Header.Set("X-Agent-Token", payload.ServerToken)
	req.Header.Set("X-Agent-Type", payload.AgentType)
	req.Header.Set("Content-Type", "application/json")

	// Отправляем через EdgeRouter с индивидуальным таймаутом 5 сек
	resp, err := DoRequest(req, 5*time.Second)
	if err != nil {
		fmt.Printf(" [❌ METRICS ERROR] Сбой отправки: %v\n", err)
		return
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusNoContent {
		fmt.Printf(" [⚠️ METRICS WARNING] Сервер вернул статус: %d\n", resp.StatusCode)
	}
}
