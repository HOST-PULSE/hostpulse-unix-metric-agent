package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unix-metric-agent/services"
)

func initLogger() {
	logsEnable := os.Getenv("HOSTPULSE_LOGS_ENABLE")

	if logsEnable == "false" {
		log.SetOutput(os.Stdout)
		log.SetFlags(log.LstdFlags | log.Lshortfile)
		log.SetPrefix("")
		fmt.Println(" [ℹ️ SYSTEM] Агент запущен в тихом режиме. Запись файла логов отключена.")
		return
	}

	logDir := "/var/log/hostpulse"
	if err := os.MkdirAll(logDir, 0755); err != nil {
		exePath, err := os.Executable()
		if err != nil {
			exePath = "."
		}
		logDir = filepath.Dir(exePath)
	}

	logFilePath := filepath.Join(logDir, "agent_metric.log")

	logFile, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		fmt.Printf(" [❌ ERROR] Не удалось создать файл лога: %v\n", err)
		log.SetOutput(os.Stdout)
		return
	}

	mw := io.MultiWriter(os.Stdout, logFile)
	log.SetOutput(mw)

	os.Stdout = logFile
	os.Stderr = logFile
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.SetPrefix("")
}

func main() {
	initLogger()

	fmt.Println("\n=======================================================")
	fmt.Printf("=== Агент системных метрик HostPulse (%s/%s) ===\n", runtime.GOOS, runtime.GOARCH)
	fmt.Println("=======================================================")

	// 1. Читаем и нормализуем URL так же, как в AGENT_DOCKER
	metricsURL := os.Getenv("HOSTPULSE_METRICS_URL")
	if metricsURL == "" {
		metricsURL = "https://zedform.kz"
	}

	if !strings.HasPrefix(metricsURL, "http://") && !strings.HasPrefix(metricsURL, "https://") {
		metricsURL = "https://" + metricsURL
	}

	// 2. Инициализируем EdgeRouter (пинг 6 узлов каждые 20 секунд, как в AGENT_DOCKER)
	services.InitEdgeClient(metricsURL, 6, 20*time.Second)

	// 3. Читаем токен авторизации хоста
	agentToken := os.Getenv("HOSTPULSE_TOKEN")
	if agentToken == "" {
		fmt.Println(" [⚠️ WARNING] HOSTPULSE_TOKEN не задан. Используется дефолтный токен тестовой среды.")
		agentToken = "default_token_123"
	}

	if os.Getenv("HOSTPULSE_SECRET") != "" {
		fmt.Println(" [🔒 SECURITY] Секретный ключ авторизации удаленных команд успешно загружен.")
	}

	fmt.Printf(" [INFO] Эндпоинт отправки телеметрии: %s\n", metricsURL)
	if len(agentToken) >= 8 {
		fmt.Printf(" [INFO] Идентификатор токена: %s...%s\n", agentToken[:4], agentToken[len(agentToken)-4:])
	}

	// 4. Запускаем воркер сбора базовых метрик (CPU, RAM, Disk) каждые 10 секунд
	go services.StartMetricsPoller(metricsURL, agentToken, 10*time.Second)

	select {}
}
