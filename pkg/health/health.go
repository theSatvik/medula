package health

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Report struct {
	CPUUsage    float64       `json:"cpu_usage"`
	MemoryUsage float64       `json:"memory_usage"`
	DiskUsage   float64       `json:"disk_usage"`
	Uptime      time.Duration `json:"uptime"`
	IsHealthy   bool          `json:"is_healthy"`
	Issues      []string      `json:"issues,omitempty"`
}

func Check() (*Report, error) {
	r := &Report{}

	cpu, err := getCPUUsage()
	if err == nil {
		r.CPUUsage = cpu
	}

	mem, err := getMemoryUsage()
	if err == nil {
		r.MemoryUsage = mem
	}

	disk, err := getDiskUsage()
	if err == nil {
		r.DiskUsage = disk
	}

	uptime, err := getUptime()
	if err == nil {
		r.Uptime = uptime
	}

	r.IsHealthy = true
	if r.CPUUsage > 90 {
		r.Issues = append(r.Issues, fmt.Sprintf("CPU usage high: %.1f%%", r.CPUUsage))
		r.IsHealthy = false
	}
	if r.MemoryUsage > 90 {
		r.Issues = append(r.Issues, fmt.Sprintf("Memory usage high: %.1f%%", r.MemoryUsage))
		r.IsHealthy = false
	}
	if r.DiskUsage > 90 {
		r.Issues = append(r.Issues, fmt.Sprintf("Disk usage high: %.1f%%", r.DiskUsage))
		r.IsHealthy = false
	}

	return r, nil
}

func getCPUUsage() (float64, error) {
	cmd := exec.Command("ps", "-A", "-o", "%cpu")
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("get cpu: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return 0, fmt.Errorf("no cpu data")
	}

	var total float64
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if val, err := strconv.ParseFloat(line, 64); err == nil {
			total += val
		}
	}

	numCPU, _ := getNumCPU()
	if numCPU > 0 {
		return total / float64(numCPU), nil
	}
	return total, nil
}

func getMemoryUsage() (float64, error) {
	cmd := exec.Command("vm_stat")
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("get memory: %w", err)
	}

	lines := strings.Split(string(out), "\n")
	var active, wired, compressed, free float64

	for _, line := range lines {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Pages active:"):
			active = parseVMStatValue(line)
		case strings.HasPrefix(line, "Pages wired down:"):
			wired = parseVMStatValue(line)
		case strings.HasPrefix(line, "Pages compressed:"):
			compressed = parseVMStatValue(line)
		case strings.HasPrefix(line, "Pages free:"):
			free = parseVMStatValue(line)
		}
	}

	used := active + wired + compressed
	total := used + free
	if total == 0 {
		return 0, fmt.Errorf("no memory data")
	}

	return (used / total) * 100, nil
}

func getDiskUsage() (float64, error) {
	cmd := exec.Command("df", "/")
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("get disk: %w", err)
	}

	lines := strings.Split(string(out), "\n")
	if len(lines) < 2 {
		return 0, fmt.Errorf("no disk data")
	}

	fields := strings.Fields(lines[1])
	if len(fields) < 5 {
		return 0, fmt.Errorf("unexpected df output")
	}

	usage := strings.TrimSuffix(fields[4], "%")
	val, err := strconv.ParseFloat(usage, 64)
	if err != nil {
		return 0, fmt.Errorf("parse disk usage: %w", err)
	}

	return val, nil
}

func getUptime() (time.Duration, error) {
	cmd := exec.Command("sysctl", "-n", "kern.boottime")
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("get boottime: %w", err)
	}

	parts := strings.Split(string(out), "sec = ")
	if len(parts) < 2 {
		return 0, fmt.Errorf("parse boottime: %s", string(out))
	}

	secStr := strings.Fields(parts[1])[0]
	sec, err := strconv.ParseInt(secStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse boot seconds: %w", err)
	}

	bootTime := time.Unix(sec, 0)
	return time.Since(bootTime), nil
}

func getNumCPU() (int, error) {
	cmd := exec.Command("sysctl", "-n", "hw.ncpu")
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("get ncpu: %w", err)
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func parseVMStatValue(line string) float64 {
	parts := strings.Split(line, ":")
	if len(parts) < 2 {
		return 0
	}
	valStr := strings.TrimSpace(strings.Fields(parts[1])[0])
	val, _ := strconv.ParseFloat(valStr, 64)
	return val
}
