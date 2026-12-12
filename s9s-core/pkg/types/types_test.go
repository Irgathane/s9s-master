package types

import (
	"testing"
	"time"
)

func TestGRPCAddress(t *testing.T) {
	cases := []struct {
		host HostRef
		want string
	}{
		{HostRef{Address: "10.0.0.1"}, "10.0.0.1:5999"},
		{HostRef{Address: "10.0.0.1", AgentPort: 5999}, "10.0.0.1:5999"},
		{HostRef{Address: "vm-web", AgentPort: 12345}, "vm-web:12345"},
		{HostRef{Address: "vm-web", AgentPort: 65535}, "vm-web:65535"},
	}
	for _, c := range cases {
		if got := c.host.GRPCAddress(); got != c.want {
			t.Errorf("GRPCAddress(%+v) = %q, want %q", c.host, got, c.want)
		}
	}
}

func TestUnitStateHelpers(t *testing.T) {
	running := &Unit{ActiveState: ActiveStateActive, SubState: SubStateRunning}
	if !running.IsRunning() || running.IsFailed() {
		t.Error("running unit misclassified")
	}
	if got := running.ColorKey(); got != "running" {
		t.Errorf("ColorKey = %q, want running", got)
	}
	failed := &Unit{ActiveState: ActiveStateFailed}
	if !failed.IsFailed() {
		t.Error("failed unit not detected")
	}
	if got := failed.ColorKey(); got != "failed" {
		t.Errorf("ColorKey = %q, want failed", got)
	}
	exited := &Unit{ActiveState: ActiveStateActive, SubState: SubStateExited}
	if got := exited.ColorKey(); got != "active" {
		t.Errorf("ColorKey = %q, want active", got)
	}
	inactive := &Unit{ActiveState: ActiveStateInactive}
	if got := inactive.ColorKey(); got != "inactive" {
		t.Errorf("ColorKey = %q, want inactive", got)
	}
}

func TestPriorityColor(t *testing.T) {
	cases := []struct {
		priority int32
		want     string
	}{
		{0, "error"}, {3, "error"}, {4, "warning"}, {5, "default"},
		{6, "default"}, {7, "debug"},
	}
	for _, c := range cases {
		l := &LogEntry{Priority: c.priority}
		if got := l.PriorityColor(); got != c.want {
			t.Errorf("PriorityColor(%d) = %q, want %q", c.priority, got, c.want)
		}
	}
}

func TestLogEntryTimeString(t *testing.T) {
	l := &LogEntry{Timestamp: time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)}
	if got := l.TimeString(); got != "15:04:05" {
		t.Errorf("TimeString = %q, want 15:04:05", got)
	}
}

func TestStatsPercentGuards(t *testing.T) {
	zero := &ContainerStats{}
	if zero.CPUPercent() != 0 || zero.MemoryPercent() != 0 {
		t.Error("zero stats must yield 0 percent, not NaN/Inf")
	}
	s := &ContainerStats{
		CPUTotalUsage:  100,
		CPUSystemUsage: 1000,
		CPUOnlineCPUs:  2,
		MemoryUsage:    512,
		MemoryLimit:    1024,
	}
	if got := s.CPUPercent(); got != 20 {
		t.Errorf("CPUPercent = %v, want 20", got)
	}
	if got := s.MemoryPercent(); got != 50 {
		t.Errorf("MemoryPercent = %v, want 50", got)
	}
}
