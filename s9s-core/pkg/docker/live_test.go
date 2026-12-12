package docker

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/eneso/s9s-core/pkg/types"
)

// TestLivePodmanReadOnly exercises the client against a real Docker/Podman
// socket. Opt-in: S9S_PODMAN_LIVE=1 go test ./internal/docker -run LivePodman -v
// Read-only: list, inspect, tail logs, one-shot stats. Creates nothing.
func TestLivePodmanReadOnly(t *testing.T) {
	if os.Getenv("S9S_PODMAN_LIVE") != "1" {
		t.Skip("set S9S_PODMAN_LIVE=1 to run against a real container socket")
	}

	c, err := NewLocalClient(10 * time.Second)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer c.Close()

	ctx := context.Background()
	resp, err := c.ListContainers(ctx, &types.ListContainersRequest{All: true})
	if err != nil {
		t.Fatalf("ListContainers: %v", err)
	}
	t.Logf("ListContainers: %d containers", len(resp.Containers))
	for _, ctr := range resp.Containers {
		t.Logf("  %s %s state=%v status=%q", ctr.ID, ctr.Name, ctr.State, ctr.Status)
	}
	if len(resp.Containers) == 0 {
		t.Log("no containers exist; inspect/logs/stats not exercised")
		return
	}

	id := resp.Containers[0].ID
	got, err := c.GetContainer(ctx, &types.GetContainerRequest{IDOrName: id})
	if err != nil {
		t.Fatalf("GetContainer: %v", err)
	}
	t.Logf("GetContainer: %s image=%s configJSON=%d bytes", got.Container.Name, got.Container.Image, len(got.ConfigJSON))

	logs, err := c.StreamContainerLogs(ctx, &types.ContainerLogsRequest{
		ContainerID: id, TailLines: 5, Stdout: true, Stderr: true, Timestamps: true,
	})
	if err != nil {
		t.Fatalf("StreamContainerLogs: %v", err)
	}
	n := 0
	for {
		r, err := logs.Recv()
		if err != nil {
			break
		}
		if r.Entry != nil {
			n++
			t.Logf("  log: %s %q", r.Entry.Timestamp.Format("15:04:05"), r.Entry.Message)
		}
	}
	logs.CloseSend()
	t.Logf("StreamContainerLogs: %d lines, ended cleanly", n)

	stats, err := c.GetContainerStats(ctx, &types.ContainerStatsRequest{ContainerID: id, Stream: false})
	if err != nil {
		t.Logf("GetContainerStats (expected to fail on a non-running container): %v", err)
		return
	}
	defer stats.CloseSend()
	if r, err := stats.Recv(); err == nil && r.Stats != nil {
		t.Logf("GetContainerStats: mem=%d/%d cpuCPUs=%d pids=%d",
			r.Stats.MemoryUsage, r.Stats.MemoryLimit, r.Stats.CPUOnlineCPUs, r.Stats.PIDsCurrent)
	} else {
		t.Logf("stats stream ended: %v", err)
	}
}
