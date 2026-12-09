package services

import (
	"encoding/binary"
	"syscall"
	"time"
)

func GetCPUUsage() float64 {
	readCpTime := func() (idle, total uint64) {
		raw, err := syscall.Sysctl("kern.cp_time")
		if err != nil {
			return 0, 0
		}
		// Sysctl в Go возвращает string, приводим к []byte (во FreeBSD kern.cp_time — массив из 5 uint64/long)
		b := []byte(raw)
		if len(b) < 40 {
			return 0, 0
		}
		// Индексы kern.cp_time: 0=user, 1=nice, 2=sys, 3=intr, 4=idle
		for i := 0; i < 5; i++ {
			val := binary.LittleEndian.Uint64(b[i*8 : (i+1)*8])
			total += val
			if i == 4 {
				idle = val
			}
		}
		return
	}

	idle1, total1 := readCpTime()
	time.Sleep(500 * time.Millisecond)
	idle2, total2 := readCpTime()

	totalDelta := float64(total2 - total1)
	idleDelta := float64(idle2 - idle1)

	if totalDelta <= 0 {
		return 0.0
	}
	return (1.0 - idleDelta/totalDelta) * 100.0
}
