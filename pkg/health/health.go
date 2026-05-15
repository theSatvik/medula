package health

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Report struct {
	CPUUsage    float64
	MemoryUsage float64
	DiskUsage   float64
	Uptime      time.Duration
	IsHealthy   bool
	Issues      []string
}

var Thresholds = struct {
	CPU    float64
	Memory float64
	Disk   float64
}{CPU: 90, Memory: 98, Disk: 90}

func Check() (*Report, error) {
	r := &Report{}
	cpu, _ := getCPUUsage()
	mem, _ := getMemoryUsage()
	disk, _ := getDiskUsage()
	uptime, _ := getUptime()
	r.CPUUsage = cpu
	r.MemoryUsage = mem
	r.DiskUsage = disk
	r.Uptime = uptime
	r.IsHealthy = true
	if cpu > Thresholds.CPU {
		r.Issues = append(r.Issues, fmt.Sprintf("CPU usage high: %.1f%%", cpu))
		r.IsHealthy = false
	}
	if mem > Thresholds.Memory {
		r.Issues = append(r.Issues, fmt.Sprintf("Memory usage high: %.1f%%", mem))
		r.IsHealthy = false
	}
	if disk > Thresholds.Disk {
		r.Issues = append(r.Issues, fmt.Sprintf("Disk usage high: %.1f%%", disk))
		r.IsHealthy = false
	}
	return r, nil
}

func getCPUUsage() (float64, error) {
	out, err := exec.Command("ps", "-A", "-o", "%cpu").Output()
	if err != nil {
		return 0, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return 0, fmt.Errorf("no cpu data")
	}
	var total float64
	for _, line := range lines[1:] {
		v, _ := strconv.ParseFloat(strings.TrimSpace(line), 64)
		total += v
	}
	ncpu, _ := numCPU()
	if ncpu > 0 {
		return total / float64(ncpu), nil
	}
	return total, nil
}

func getMemoryUsage() (float64, error) {
	out, err := exec.Command("vm_stat").Output()
	if err != nil {
		return 0, err
	}
	var active, wired, compressed, free float64
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Pages active:"):
			active = parseVMValue(line)
		case strings.HasPrefix(line, "Pages wired down:"):
			wired = parseVMValue(line)
		case strings.HasPrefix(line, "Pages compressed:"):
			compressed = parseVMValue(line)
		case strings.HasPrefix(line, "Pages free:"):
			free = parseVMValue(line)
		}
	}
	used := active + wired
	total := used + free + compressed
	if total == 0 {
		return 0, fmt.Errorf("no memory data")
	}
	return used / total * 100, nil
}

func getDiskUsage() (float64, error) {
	out, err := exec.Command("df", "/").Output()
	if err != nil {
		return 0, err
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) < 2 {
		return 0, fmt.Errorf("no disk data")
	}
	fields := strings.Fields(lines[1])
	if len(fields) < 5 {
		return 0, fmt.Errorf("unexpected df output")
	}
	return strconv.ParseFloat(strings.TrimSuffix(fields[4], "%"), 64)
}

func getUptime() (time.Duration, error) {
	out, err := exec.Command("sysctl", "-n", "kern.boottime").Output()
	if err != nil {
		return 0, err
	}
	parts := strings.Split(string(out), "sec = ")
	if len(parts) < 2 {
		return 0, fmt.Errorf("parse boottime: %s", string(out))
	}
	secStr := strings.TrimRight(strings.Fields(parts[1])[0], ",")
	sec, _ := strconv.ParseInt(secStr, 10, 64)
	return time.Since(time.Unix(sec, 0)), nil
}

func numCPU() (int, error) {
	out, err := exec.Command("sysctl", "-n", "hw.ncpu").Output()
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func parseVMValue(line string) float64 {
	parts := strings.Split(line, ":")
	if len(parts) < 2 {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(strings.Fields(parts[1])[0]), 64)
	return v
}
