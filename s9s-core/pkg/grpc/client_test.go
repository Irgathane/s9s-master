package grpc

import (
	"context"
	"testing"
	"time"

	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/auth"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
)

func TestAuthCtxSignsRequests(t *testing.T) {
	kp, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	token := auth.NewToken(kp, "controller")
	c, err := NewClientWithToken("127.0.0.1:5999", token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	gc := c.(*grpcClient)

	req := &pb.ListUnitsRequest{All: true}
	ctx, err := gc.authCtx(context.Background(), pb.SystemdService_ListUnits_FullMethodName, req)
	if err != nil {
		t.Fatal(err)
	}
	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		t.Fatal("no metadata attached")
	}
	payload, _ := proto.Marshal(req)
	keys := &auth.AuthorizedKeysFile{Keys: []auth.AuthorizedKey{
		{Name: "controller", PublicKey: auth.PublicKeyToString(kp.PublicKey)},
	}}
	if _, err := auth.VerifyRequestMetadata(md, pb.SystemdService_ListUnits_FullMethodName, payload, keys, time.Now()); err != nil {
		t.Fatalf("attached metadata fails verification: %v", err)
	}

	// Without a token the context passes through untouched.
	plain, err := NewClient("127.0.0.1:5999")
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	ctx2, err := plain.(*grpcClient).authCtx(context.Background(), "m", req)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := metadata.FromOutgoingContext(ctx2); ok {
		t.Error("tokenless client attached metadata")
	}
}

// Newer grpc releases refuse a client without explicit transport credentials;
// NewClient must default to plaintext (v2 spec) so it works with no opts.
func TestNewClientWithoutOpts(t *testing.T) {
	c, err := NewClient("127.0.0.1:5999")
	if err != nil {
		t.Fatalf("NewClient without opts: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestHostRefRoundtrip(t *testing.T) {
	h := types.HostRef{Name: "vm-web", Address: "10.0.0.2", AgentPort: 5999}
	got := fromPBHostRef(toPBHostRef(h))
	if got != h {
		t.Errorf("roundtrip = %+v, want %+v", got, h)
	}
}

func TestUnitConversion(t *testing.T) {
	pbUnit := &pb.Unit{
		Name:         "cron.service",
		Description:  "Regular background program processing daemon",
		LoadState:    pb.UnitLoadState_LOAD_STATE_LOADED,
		ActiveState:  pb.UnitActiveState_ACTIVE_STATE_ACTIVE,
		SubState:     pb.UnitSubState_SUB_STATE_RUNNING,
		MainPid:      1234,
		FragmentPath: "/usr/lib/systemd/system/cron.service",
		Properties:   map[string]string{"MainPID": "1234"},
		Host:         &pb.HostRef{Name: "local", Address: "127.0.0.1"},
	}
	got := fromPBUnit(pbUnit)
	if got.Name != "cron.service" || got.MainPID != 1234 {
		t.Errorf("unit mapping wrong: %+v", got)
	}
	if got.LoadState != types.LoadStateLoaded ||
		got.ActiveState != types.ActiveStateActive ||
		got.SubState != types.SubStateRunning {
		t.Errorf("enum mapping wrong: %+v", got)
	}
	if !got.IsRunning() {
		t.Error("converted unit should be running")
	}
	if got.Properties["MainPID"] != "1234" || got.Host.Name != "local" {
		t.Error("properties/host not converted")
	}
}

func TestLogEntryConversion(t *testing.T) {
	pbEntry := &pb.LogEntry{
		TimestampUs:      1700000000123456,
		Message:          "hello",
		Priority:         3,
		UnitName:         "cron.service",
		SyslogIdentifier: "CRON",
		Fields:           map[string]string{"_PID": "42"},
	}
	got := fromPBLogEntry(pbEntry)
	if got.Timestamp.UnixMicro() != 1700000000123456 {
		t.Errorf("timestamp = %v, want µs precision", got.Timestamp)
	}
	if got.Message != "hello" || got.Priority != 3 || got.PriorityColor() != "error" {
		t.Errorf("entry mapping wrong: %+v", got)
	}
	if got.Fields["_PID"] != "42" {
		t.Error("fields not converted")
	}
}

func TestStreamLogsRequestConversion(t *testing.T) {
	start := time.Unix(1700000000, 0)
	end := time.Unix(1700003600, 0)
	req := &types.StreamLogsRequest{
		Host:       types.HostRef{Name: "vm-web", Address: "10.0.0.2", AgentPort: 5999},
		UnitName:   "nginx.service",
		TailLines:  200,
		Follow:     true,
		TimeRange:  &types.TimeRange{Start: start, End: end},
		Priorities: []int32{0, 1, 2, 3},
	}
	got := toPBStreamLogsRequest(req)
	if got.UnitName != "nginx.service" || got.TailLines != 200 || !got.Follow {
		t.Errorf("request mapping wrong: %+v", got)
	}
	if got.TimeRange.StartUs != start.UnixMicro() || got.TimeRange.EndUs != end.UnixMicro() {
		t.Error("time range not converted to µs")
	}
	if len(got.Priorities) != 4 {
		t.Error("priorities not converted")
	}

	noRange := toPBStreamLogsRequest(&types.StreamLogsRequest{UnitName: "x.service"})
	if noRange.TimeRange != nil {
		t.Error("nil TimeRange should stay nil")
	}
}

func TestContainerConversion(t *testing.T) {
	created := time.Unix(1700000000, 0)
	pbCtr := &pb.Container{
		Id:        "abcdef123456",
		Name:      "web",
		Image:     "nginx:latest",
		ImageId:   "1234567890ab",
		State:     pb.ContainerState_CONTAINER_STATE_RUNNING,
		Status:    "Up 2 hours",
		Labels:    map[string]string{"app": "web"},
		Ports:     map[string]string{"8080/tcp": "80/tcp"},
		CreatedAt: created.Unix(),
		Host:      &pb.HostRef{Name: "vm-web"},
	}
	got := fromPBContainer(pbCtr)
	if got.ID != "abcdef123456" || got.Name != "web" || !got.IsRunning() {
		t.Errorf("container mapping wrong: %+v", got)
	}
	if !got.CreatedAt.Equal(created) {
		t.Error("created not converted")
	}
	if got.Labels["app"] != "web" || got.Ports["8080/tcp"] != "80/tcp" {
		t.Error("labels/ports not converted")
	}
}

func TestContainerStatsConversion(t *testing.T) {
	pbStats := &pb.ContainerStats{
		ContainerId:     "abcdef123456",
		TimestampUs:     1700000000000000,
		CpuTotalUsage:   100,
		CpuSystemUsage:  1000,
		CpuOnlineCpus:   2,
		MemoryUsage:     512,
		MemoryLimit:     1024,
		MemoryMaxUsage:  768,
		NetworkRxBytes:  11,
		NetworkTxBytes:  22,
		BlockReadBytes:  100,
		BlockWriteBytes: 200,
		PidsCurrent:     5,
	}
	got := fromPBContainerStats(pbStats)
	if got.ContainerID != "abcdef123456" || got.PIDsCurrent != 5 {
		t.Errorf("stats mapping wrong: %+v", got)
	}
	if got.CPUPercent() != 20 || got.MemoryPercent() != 50 {
		t.Error("percent math wrong after conversion")
	}

	resp := fromPBContainerStatsResponse(&pb.ContainerStatsResponse{StreamEnded: true})
	if resp.Stats != nil || !resp.StreamEnded {
		t.Error("ended stats response should carry no stats")
	}
}

func TestControlActionCasts(t *testing.T) {
	req := &types.ControlUnitRequest{
		Name:    "cron.service",
		Action:  types.UnitControlRestart,
		Confirm: true,
	}
	if got := toPBControlUnitRequest(req); got.Action != pb.UnitControlAction_UNIT_CONTROL_RESTART {
		t.Errorf("unit action cast wrong: %v", got.Action)
	}
	creq := &types.ControlContainerRequest{
		ContainerID: "abc",
		Action:      types.ContainerControlStop,
		Timeout:     10,
	}
	if got := toPBControlContainerRequest(creq); got.Action != pb.ContainerControlAction_CONTAINER_CONTROL_STOP || got.Timeout != 10 {
		t.Errorf("container action cast wrong: %v", got.Action)
	}
}

// Sparse responses (nil Host/Info/Unit) must convert to zero values, never
// panic — a half-filled agent response is data, not a crash.
func TestConversionsTolerateNilSubmessages(t *testing.T) {
	resp := fromPBHealthCheckResponse(&pb.HealthCheckResponse{Healthy: true})
	if !resp.Healthy || resp.Info.Hostname != "" {
		t.Errorf("nil Info should convert to zero HostInfo: %+v", resp)
	}
	info := fromPBHostInfo(&pb.HostInfo{Hostname: "x"})
	if info.Host.Name != "" {
		t.Errorf("nil Host should convert to zero HostRef: %+v", info.Host)
	}
	if u := fromPBUnit(nil); u.Name != "" {
		t.Error("nil Unit should convert to zero Unit")
	}
	if c := fromPBContainer(nil); c.ID != "" {
		t.Error("nil Container should convert to zero Container")
	}
}

func TestStreamLogsResponseConversion(t *testing.T) {
	resp := fromPBStreamLogsResponse(&pb.StreamLogsResponse{
		StreamEnded: true,
		EndReason:   "permission denied",
	})
	if resp.Entry != nil || !resp.StreamEnded || resp.EndReason != "permission denied" {
		t.Errorf("ended response mapping wrong: %+v", resp)
	}
}
