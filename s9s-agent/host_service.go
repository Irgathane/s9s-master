package main

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"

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
		Hostname:       hostname,
		Os:             prettyOS(),
		Kernel:         readFileTrimmed("/proc/sys/kernel/osrelease"),
		Arch:           runtime.GOARCH,
		UptimeSeconds:  uptimeSeconds(),
		AgentConnected: true,
		AgentVersion:   agentVersion,
	}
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
