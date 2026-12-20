package services

import (
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestParseLinuxMountsUnescapesAndSkipsPseudoFilesystems(t *testing.T) {
	data := "/dev/sda1 / ext4 rw,relatime 0 0\n" +
		"proc /proc proc rw,nosuid,nodev 0 0\n" +
		"/dev/disk/by-label/My\\040Disk /mnt/back\\040up xfs ro,noatime 0 0\n" +
		"tmpfs /run tmpfs rw 0 0\n" +
		"server:/export /mnt/nfs nfs4 rw 0 0\n" +
		"sshfs /mnt/ssh fuse.sshfs rw 0 0\n" +
		"zroot/ROOT/default /var zfs rw 0 0\n"

	got := parseLinuxMounts(data)

	if len(got) != 3 {
		t.Fatalf("parseLinuxMounts() returned %d entries, want 3: %#v", len(got), got)
	}
	if got[0].Device != "/dev/sda1" || got[0].Mountpoint != "/" || got[0].Fstype != "ext4" || got[0].ReadOnly {
		t.Fatalf("root mount parsed incorrectly: %#v", got[0])
	}
	if got[1].Device != "/dev/disk/by-label/My Disk" || got[1].Mountpoint != "/mnt/back up" || !got[1].ReadOnly {
		t.Fatalf("escaped mount parsed incorrectly: %#v", got[1])
	}
	if got[2].Fstype != "zfs" {
		t.Fatalf("zfs mount parsed incorrectly: %#v", got[2])
	}
}

func TestDiskUsageFromStatHandlesInodes(t *testing.T) {
	got, ok := diskUsageFromStat(
		"/dev/sda1", "/", "ext4",
		1024, 256, 1000, 100, 1024*1024, false,
	)
	if !ok {
		t.Fatal("diskUsageFromStat() returned false for valid counters")
	}
	if got.TotalGB != 1 || got.UsedGB != 0.75 || got.FreeGB != 0.25 {
		t.Fatalf("disk GB values = %#v", got)
	}
	if got.UsedPercent != 75 || got.InodeUsedPercent == nil || *got.InodeUsedPercent != 90 {
		t.Fatalf("disk percentages = %#v", got)
	}
	if got.Device != "/dev/sda1" || got.Mountpoint != "/" || got.Fstype != "ext4" {
		t.Fatalf("disk identity = %#v", got)
	}
}

func TestDiskUsageFromStatOmitsInodesForZeroInodeFilesystem(t *testing.T) {
	got, ok := diskUsageFromStat("/dev/sda1", "/", "ext4", 1024, 256, 0, 0, 1024*1024, true)

	if !ok {
		t.Fatal("diskUsageFromStat() returned false for valid block counters")
	}
	if got.InodeUsedPercent != nil {
		t.Fatalf("InodeUsedPercent = %v, want nil for zero inode counters", *got.InodeUsedPercent)
	}
	if !got.ReadOnly {
		t.Fatal("ReadOnly = false, want true")
	}
}

func TestParseLoadAvgAcceptsLinuxShape(t *testing.T) {
	input := "0.15 0.10 0.05 1/250 1234\n"
	one, five, fifteen, err := parseLoadAvg(input)
	if err != nil {
		t.Fatalf("parseLoadAvg(%q) error = %v", input, err)
	}
	if one != 0.15 || five != 0.10 || fifteen != 0.05 {
		t.Fatalf("parseLoadAvg(%q) = %v %v %v", input, one, five, fifteen)
	}
	if _, _, _, err := parseLoadAvg("only-two 0.1"); err == nil {
		t.Fatal("parseLoadAvg() error = nil for malformed input")
	}
}

func TestDecodeFreeBSDLoadAvgFromBinaryStruct(t *testing.T) {
	raw := make([]byte, 24)
	binary.LittleEndian.PutUint32(raw[0:4], 300)
	binary.LittleEndian.PutUint32(raw[4:8], 200)
	binary.LittleEndian.PutUint32(raw[8:12], 100)
	binary.LittleEndian.PutUint64(raw[16:24], 2000)

	one, five, fifteen, err := decodeFreeBSDLoadAvg(raw)

	if err != nil {
		t.Fatalf("decodeFreeBSDLoadAvg() error = %v", err)
	}
	if one != 0.15 || five != 0.10 || fifteen != 0.05 {
		t.Fatalf("decodeFreeBSDLoadAvg() = %v %v %v", one, five, fifteen)
	}
	if _, _, _, err := decodeFreeBSDLoadAvg(raw[:16]); err == nil {
		t.Fatal("decodeFreeBSDLoadAvg() accepted a truncated struct")
	}
}

func TestParseUptimeSeconds(t *testing.T) {
	got, err := parseUptimeSeconds("12345.67 999.00\n")
	if err != nil {
		t.Fatalf("parseUptimeSeconds() error = %v", err)
	}
	if got != 12345 {
		t.Fatalf("parseUptimeSeconds() = %d, want 12345", got)
	}
}

func TestParseSwapPercent(t *testing.T) {
	got, err := parseSwapPercent("MemTotal: 1000 kB\nSwapTotal: 1000 kB\nSwapFree: 250 kB\n")
	if err != nil {
		t.Fatalf("parseSwapPercent() error = %v", err)
	}
	if got != 75 {
		t.Fatalf("parseSwapPercent() = %v, want 75", got)
	}

	got, err = parseSwapPercent("MemTotal: 1000 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB\n")
	if err != nil || got != 0 {
		t.Fatalf("no-swap parse = %v, %v; want 0, nil", got, err)
	}
}

func TestParseFreeBSDSwapPercent(t *testing.T) {
	output := "Device          1K-blocks     Used    Avail Capacity\n" +
		"/dev/ada0p3       1048576   262144   786432    25%\n" +
		"/dev/ada0p4        524288   131072   393216    25%\n"

	got, err := parseFreeBSDSwapPercent(output)

	if err != nil {
		t.Fatalf("parseFreeBSDSwapPercent() error = %v", err)
	}
	if got != 25 {
		t.Fatalf("parseFreeBSDSwapPercent() = %v, want 25", got)
	}
}

func TestParseZFSPools(t *testing.T) {
	out := "zroot\t1073741824\t268435456\t805306368\tONLINE\n" +
		"tank 2147483648 0 2147483648 DEGRADED\n"

	got := parseZFSPools(out)

	if len(got) != 2 {
		t.Fatalf("parseZFSPools() returned %d pools: %#v", len(got), got)
	}
	if got[0].Name != "zroot" || got[0].Health != "ONLINE" || got[0].TotalGB != 1 || got[0].UsedGB != 0.25 || got[0].UsedPercent != 25 {
		t.Fatalf("first pool = %#v", got[0])
	}
	if got[1].Name != "tank" || got[1].Health != "DEGRADED" || got[1].UsedGB != 0 {
		t.Fatalf("second pool = %#v", got[1])
	}
}

func TestMetricsPayloadMarshalsExtendedFields(t *testing.T) {
	load1 := 0.15
	uptime := int64(12345)
	payload := MetricsPayload{
		AgentType:     "metrics_agent_unix",
		ServerToken:   "token",
		CPUUsage:      1.5,
		MemUsage:      2.5,
		DiskUsage:     3.5,
		AgentVersion:  "v1.0.8",
		LoadAvg1:      &load1,
		UptimeSeconds: &uptime,
		Disks: []DiskUsage{{
			Device: "/dev/sda1", Mountpoint: "/", Fstype: "ext4",
			TotalGB: 1, UsedGB: 0.75, FreeGB: 0.25, UsedPercent: 75,
		}},
		ZFSPools: []ZFSPool{{Name: "zroot", Health: "ONLINE", TotalGB: 1, UsedGB: 0.25, UsedPercent: 25}},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	for _, key := range []string{"agent_version", "load_avg1", "uptime_seconds", "disks", "zfs_pools"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("payload missing JSON field %q: %s", key, body)
		}
	}
}

func TestMetricsPayloadKeepsLegitimateZeros(t *testing.T) {
	zero := 0.0
	uptime := int64(0)
	payload := MetricsPayload{
		LoadAvg1:      &zero,
		LoadAvg5:      &zero,
		LoadAvg15:     &zero,
		SwapUsage:     &zero,
		UptimeSeconds: &uptime,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	for _, key := range []string{"load_avg1", "load_avg5", "load_avg15", "swap_usage", "uptime_seconds"} {
		value, ok := got[key]
		if !ok {
			t.Fatalf("payload dropped legitimate zero %q: %s", key, body)
		}
		if value != float64(0) {
			t.Fatalf("payload field %q = %v, want 0", key, value)
		}
	}
}
