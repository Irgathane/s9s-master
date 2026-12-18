package main

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	pb "github.com/eneso/s9s-core/gen/proto"
)

const agentVersion = "0.1.0"

type HostService struct {
	pb.UnimplementedHostServiceServer
}

func (s *HostService) HealthCheck(ctx context.Context, req *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	return &pb.HealthCheckResponse{
		Healthy: true,
		Message: "ok",
		Info:    hostInfo(),
	}, nil
}

func (s *HostService) GetHostInfo(ctx context.Context, req *pb.HealthCheckRequest) (*pb.HostInfo, error) {
	return hostInfo(), nil
}

func hostInfo() *pb.HostInfo {
	hostname, _ := os.Hostname()
	return &pb.HostInfo{
		Host: &pb.HostRef{
			Name:    "local",
			Address: "127.0.0.1",
		},
		Hostname:         hostname,
		Os:               prettyOS(),
		Kernel:           readFileTrimmed("/proc/sys/kernel/osrelease"),
		Arch:             runtime.GOARCH,
		UptimeSeconds:    uptimeSeconds(),
		AgentConnected:   true,
		AgentVersion:     agentVersion,
		CpuPercent:       cpuPercent(),
		MemoryPercent:    memoryPercent(),
		DiskTotalBytes:   diskTotalBytes(),
		DiskUsedBytes:    diskUsedBytes(),
		DiskFreeBytes:    diskFreeBytes(),
		NetRxBytesPerSec: netRxBytesPerSec(),
		NetTxBytesPerSec: netTxBytesPerSec(),
		DockerAvailable:  dockerAvailable(),
	}
}

// dockerAvailable checks if Docker or Podman socket is accessible
func dockerAvailable() bool {
	// Check common Docker/Podman socket paths
	sockets := []string{
		"/var/run/docker.sock",
		"/run/podman/podman.sock",
	}
	for _, socket := range sockets {
		if _, err := os.Stat(socket); err == nil {
			return true
		}
	}
	return false
}

func prettyOS() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return runtime.GOOS
}

func readFileTrimmed(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func uptimeSeconds() int64 {
	fields := strings.Fields(readFileTrimmed("/proc/uptime"))
	if len(fields) == 0 {
		return 0
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return int64(secs)
}

// cpuPercent reads /proc/stat and returns total CPU usage as a whole percentage (0-100).
func cpuPercent() int64 {
	// Read two samples 200ms apart
	stat1 := readCPUStat()
	time.Sleep(200 * time.Millisecond)
	stat2 := readCPUStat()

	total1 := stat1.user + stat1.nice + stat1.system + stat1.idle + stat1.iowait + stat1.irq + stat1.softirq + stat1.steal
	total2 := stat2.user + stat2.nice + stat2.system + stat2.idle + stat2.iowait + stat2.irq + stat2.softirq + stat2.steal

	idle1 := stat1.idle + stat1.iowait
	idle2 := stat2.idle + stat2.iowait

	totalDelta := total2 - total1
	idleDelta := idle2 - idle1

	if totalDelta == 0 {
		return 0
	}
	usage := 100 * (totalDelta - idleDelta) / totalDelta
	if usage < 0 {
		usage = 0
	}
	if usage > 100 {
		usage = 100
	}
	return int64(usage)
}

type cpuStat struct {
	user, nice, system, idle, iowait, irq, softirq, steal uint64
}

func readCPUStat() cpuStat {
	data := readFileTrimmed("/proc/stat")
	lines := strings.Split(data, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "cpu ") {
			fields := strings.Fields(line)
			if len(fields) < 9 {
				return cpuStat{}
			}
			var s cpuStat
			s.user, _ = strconv.ParseUint(fields[1], 10, 64)
			s.nice, _ = strconv.ParseUint(fields[2], 10, 64)
			s.system, _ = strconv.ParseUint(fields[3], 10, 64)
			s.idle, _ = strconv.ParseUint(fields[4], 10, 64)
			s.iowait, _ = strconv.ParseUint(fields[5], 10, 64)
			s.irq, _ = strconv.ParseUint(fields[6], 10, 64)
			s.softirq, _ = strconv.ParseUint(fields[7], 10, 64)
			s.steal, _ = strconv.ParseUint(fields[8], 10, 64)
			return s
		}
	}
	return cpuStat{}
}

// memoryPercent reads /proc/meminfo and returns RAM usage as whole percentage (0-100).
func memoryPercent() int64 {
	data := readFileTrimmed("/proc/meminfo")
	var memTotal, memAvailable uint64
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				memTotal, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		}
		if strings.HasPrefix(line, "MemAvailable:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				memAvailable, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		}
	}
	if memTotal == 0 {
		return 0
	}
	used := memTotal - memAvailable
	return int64(100 * used / memTotal)
}

// diskTotalBytes/Used/Free read df -h / equivalent via /proc/self/mountinfo or statfs.
func diskTotalBytes() int64 {
	var stat unix.Statfs_t
	if err := unix.Statfs("/", &stat); err != nil {
		return 0
	}
	return int64(stat.Blocks * uint64(stat.Bsize))
}

func diskUsedBytes() int64 {
	var stat unix.Statfs_t
	if err := unix.Statfs("/", &stat); err != nil {
		return 0
	}
	return int64((stat.Blocks - stat.Bfree) * uint64(stat.Bsize))
}

func diskFreeBytes() int64 {
	var stat unix.Statfs_t
	if err := unix.Statfs("/", &stat); err != nil {
		return 0
	}
	return int64(stat.Bavail * uint64(stat.Bsize))
}

// netRxBytesPerSec / netTxBytesPerSec read /proc/net/dev and compute bytes/sec
// by sampling twice 200ms apart.
func netRxBytesPerSec() int64 {
	rx1, _ := readNetDev()
	time.Sleep(200 * time.Millisecond)
	rx2, _ := readNetDev()

	deltaRx := rx2 - rx1

	// Convert to per-second (sample was 200ms = 0.2s)
	return int64(float64(deltaRx) / 0.2)
}

func netTxBytesPerSec() int64 {
	_, tx1 := readNetDev()
	time.Sleep(200 * time.Millisecond)
	_, tx2 := readNetDev()

	deltaTx := tx2 - tx1

	return int64(float64(deltaTx) / 0.2)
}

func readNetDev() (rx, tx uint64) {
	data := readFileTrimmed("/proc/net/dev")
	lines := strings.Split(data, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "lo:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 10 {
			continue
		}
		// fields[1] = rx_bytes, fields[9] = tx_bytes
		rxBytes, _ := strconv.ParseUint(fields[1], 10, 64)
		txBytes, _ := strconv.ParseUint(fields[9], 10, 64)
		rx += rxBytes
		tx += txBytes
	}
	return rx, tx
}
