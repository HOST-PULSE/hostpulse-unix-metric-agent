//go:build linux

package services

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

func GetCPUUsage() float64 {
	readStats := func() (idle, total float64) {
		file, err := os.Open("/proc/stat")
		if err != nil {
			return 0, 0
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		if scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) > 4 && fields[0] == "cpu" {
				var sum float64
				for i := 1; i < len(fields); i++ {
					val, _ := strconv.ParseFloat(fields[i], 64)
					sum += val
					if i == 4 { // idle
						idle = val
					}
				}
				total = sum
			}
		}
		return
	}

	idle1, total1 := readStats()
	time.Sleep(500 * time.Millisecond)
	idle2, total2 := readStats()

	totalDelta := total2 - total1
	idleDelta := idle2 - idle1

	if totalDelta <= 0 {
		return 0.0
	}
	return (1.0 - idleDelta/totalDelta) * 100.0
}
