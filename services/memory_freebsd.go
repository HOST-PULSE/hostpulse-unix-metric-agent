package services

import "syscall"

func GetMemoryUsage() float64 {
	totalPages, err := syscall.SysctlUint32("vm.stats.vm.v_page_count")
	if err != nil || totalPages == 0 {
		return 0.0
	}

	freePages, _ := syscall.SysctlUint32("vm.stats.vm.v_free_count")
	inactivePages, _ := syscall.SysctlUint32("vm.stats.vm.v_inactive_count")
	cachePages, _ := syscall.SysctlUint32("vm.stats.vm.v_cache_count")

	// Во FreeBSD доступная память = Free + Inactive + Cache
	availPages := float64(freePages + inactivePages + cachePages)
	total := float64(totalPages)

	if availPages > total {
		availPages = total
	}
	return ((total - availPages) / total) * 100.0
}
