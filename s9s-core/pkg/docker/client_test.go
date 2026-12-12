package docker

import (
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"

	"github.com/eneso/s9s-core/pkg/types"
)

func TestParseContainerState(t *testing.T) {
	cases := map[string]types.ContainerState{
		"created":    types.ContainerStateCreated,
		"running":    types.ContainerStateRunning,
		"paused":     types.ContainerStatePaused,
		"restarting": types.ContainerStateRestarting,
		"exited":     types.ContainerStateExited,
		"dead":       types.ContainerStateDead,
		"removing":   types.ContainerStateRemoving,
		"weird":      types.ContainerStateUnspecified,
	}
	for in, want := range cases {
		if got := parseContainerState(in); got != want {
			t.Errorf("parseContainerState(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestShortID(t *testing.T) {
	cases := map[string]string{
		"abcdef1234567890abcdef":  "abcdef123456",
		"short":                   "short",
		"":                        "",
		"sha256:abcdef1234567890": "abcdef123456",
	}
	for in, want := range cases {
		if got := shortID(in); got != want {
			t.Errorf("shortID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFirstName(t *testing.T) {
	if got := firstName(nil); got != "" {
		t.Errorf("firstName(nil) = %q, want empty", got)
	}
	if got := firstName([]string{"/web", "/other"}); got != "web" {
		t.Errorf("firstName = %q, want web", got)
	}
}

func TestContainerToType(t *testing.T) {
	host := types.HostRef{Name: "vm-web", Address: "10.0.0.2"}
	ctr := container.Summary{
		ID:      "abcdef1234567890",
		Names:   []string{"/web"},
		Image:   "nginx:latest",
		ImageID: "sha256:1234567890abcdef",
		State:   "running",
		Status:  "Up 2 hours",
		Labels:  map[string]string{"app": "web"},
		Ports: []container.Port{
			{IP: "0.0.0.0", PrivatePort: 80, PublicPort: 8080, Type: "tcp"},
		},
		Created: 1700000000,
	}
	got := containerToType(ctr, host)
	if got.ID != "abcdef123456" || got.Name != "web" || got.ImageID != "1234567890ab" {
		t.Errorf("mapping wrong: %+v", got)
	}
	if got.State != types.ContainerStateRunning || !got.IsRunning() {
		t.Error("state not mapped")
	}
	if got.Ports["0.0.0.0:8080/tcp"] != "80/tcp" {
		t.Errorf("ports not mapped: %v", got.Ports)
	}
	if !got.CreatedAt.Equal(time.Unix(1700000000, 0)) || got.Host != host {
		t.Error("created/host not mapped")
	}

	// Podman can return short IDs and no names; must not panic.
	containerToType(container.Summary{ID: "abc", ImageID: "sha256:x"}, host)
}

func TestInspectToType(t *testing.T) {
	host := types.HostRef{Name: "local"}
	ctr := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:      "abcdef1234567890",
			Name:    "/web",
			Created: "2026-01-02T03:04:05.123456789Z",
			Image:   "sha256:1234567890abcdef",
			State: &container.State{
				Status:     "running",
				StartedAt:  "2026-01-02T03:04:06Z",
				FinishedAt: "0001-01-01T00:00:00Z",
			},
		},
		Config: &container.Config{
			Image:  "nginx:latest",
			Labels: map[string]string{"app": "web"},
		},
		NetworkSettings: &container.NetworkSettings{
			NetworkSettingsBase: container.NetworkSettingsBase{
				Ports: nat.PortMap{
					"80/tcp": []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "8080"}},
				},
			},
		},
	}
	got := inspectToType(ctr, host)
	if got.ID != "abcdef123456" || got.Name != "web" || got.Image != "nginx:latest" {
		t.Errorf("mapping wrong: %+v", got)
	}
	if got.State != types.ContainerStateRunning {
		t.Error("state not mapped")
	}
	if got.Ports["0.0.0.0:8080/tcp"] != "80/tcp" {
		t.Errorf("ports not mapped: %v", got.Ports)
	}
	if got.CreatedAt.IsZero() || got.StartedAt.IsZero() {
		t.Error("timestamps not parsed")
	}

	// A partial response (nil Config/State/NetworkSettings) must not panic.
	inspectToType(container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{ID: "x"},
	}, host)
}

func TestStatsToType(t *testing.T) {
	read := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s := container.Stats{
		ID:   "abcdef1234567890",
		Read: read,
		CPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 100},
			SystemUsage: 1000,
			OnlineCPUs:  2,
		},
		MemoryStats: container.MemoryStats{Usage: 512, Limit: 1024, MaxUsage: 768},
		Networks: map[string]container.NetworkStats{
			"eth0": {RxBytes: 10, TxBytes: 20},
			"eth1": {RxBytes: 1, TxBytes: 2},
		},
		BlkioStats: container.BlkioStats{
			IoServiceBytesRecursive: []container.BlkioStatEntry{
				{Op: "Read", Value: 100},
				{Op: "write", Value: 200}, // Podman uses lowercase ops
			},
		},
		PidsStats: container.PidsStats{Current: 5},
	}
	got := statsToType(s, "req-id")
	if got.ContainerID != "abcdef123456" {
		t.Errorf("ID = %q, want stats ID preferred", got.ContainerID)
	}
	if !got.Timestamp.Equal(read) {
		t.Error("Read timestamp not used")
	}
	if got.CPUTotalUsage != 100 || got.CPUSystemUsage != 1000 || got.CPUOnlineCPUs != 2 {
		t.Errorf("cpu mapping wrong: %+v", got)
	}
	if got.MemoryUsage != 512 || got.MemoryLimit != 1024 || got.MemoryMaxUsage != 768 {
		t.Errorf("memory mapping wrong: %+v", got)
	}
	if got.NetworkRxBytes != 11 || got.NetworkTxBytes != 22 {
		t.Errorf("network sums wrong: %+v", got)
	}
	if got.BlockReadBytes != 100 || got.BlockWriteBytes != 200 {
		t.Errorf("blkio sums wrong (case-insensitive op?): %+v", got)
	}
	if got.PIDsCurrent != 5 {
		t.Error("pids not mapped")
	}
	if got.CPUPercent() != 20 || got.MemoryPercent() != 50 {
		t.Error("percent math wrong")
	}
}

func TestStatsToTypePodmanFallbacks(t *testing.T) {
	// Podman may omit OnlineCPUs; per-CPU usage is the fallback.
	s := container.Stats{
		CPUStats: container.CPUStats{
			CPUUsage: container.CPUUsage{TotalUsage: 1, PercpuUsage: []uint64{1, 2, 3, 4}},
		},
	}
	if got := statsToType(s, "id"); got.CPUOnlineCPUs != 4 {
		t.Errorf("OnlineCPUs fallback = %d, want 4", got.CPUOnlineCPUs)
	}

	// Neither present: host CPU count, never zero.
	s = container.Stats{}
	if got := statsToType(s, "id"); got.CPUOnlineCPUs == 0 {
		t.Error("OnlineCPUs must never be 0")
	}
}
