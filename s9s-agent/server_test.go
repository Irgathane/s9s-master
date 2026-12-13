package main

import (
	"context"
	"net"
	"os/exec"
	"strconv"
	"testing"
	"time"

	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/auth"
	s9sgrpc "github.com/eneso/s9s-core/pkg/grpc"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

// startTestServer runs the agent on an in-memory connection: no network, no
// systemd needed for the auth and host RPCs.
func startTestServer(t *testing.T) (*bufconn.Listener, *auth.KeyPair, *Server) {
	t.Helper()
	kp, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	cfg := &Config{}
	cfg.Agent.AuthorizedKeys = []auth.AuthorizedKey{
		{Name: "controller", PublicKey: auth.PublicKeyToString(kp.PublicKey)},
	}
	srv := NewServer(cfg)
	lis := bufconn.Listen(1024 * 1024)
	go srv.Serve(lis)
	t.Cleanup(func() { srv.Shutdown(2 * time.Second) })
	return lis, kp, srv
}

func dialOpts(lis *bufconn.Listener) []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	}
}

func dialClient(t *testing.T, lis *bufconn.Listener, token *auth.Token) s9sgrpc.AgentClient {
	t.Helper()
	var c s9sgrpc.AgentClient
	var err error
	if token != nil {
		c, err = s9sgrpc.NewClientWithToken("passthrough:///bufnet", token, dialOpts(lis)...)
	} else {
		c, err = s9sgrpc.NewClient("passthrough:///bufnet", dialOpts(lis)...)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestHealthCheckAuthenticated(t *testing.T) {
	lis, kp, _ := startTestServer(t)
	c := dialClient(t, lis, auth.NewToken(kp, "controller"))

	resp, err := c.HealthCheck(context.Background(), &types.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Healthy || resp.Info.Hostname == "" || resp.Info.AgentVersion != agentVersion {
		t.Errorf("health response wrong: %+v", resp)
	}

	info, err := c.GetHostInfo(context.Background(), &types.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if info.Kernel == "" || info.UptimeSeconds <= 0 {
		t.Errorf("host info incomplete: %+v", info)
	}
}

func TestUnauthenticatedRejected(t *testing.T) {
	lis, _, _ := startTestServer(t)
	c := dialClient(t, lis, nil) // no token: no signed metadata

	_, err := c.HealthCheck(context.Background(), &types.HealthCheckRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("want Unauthenticated, got %v", err)
	}
}

func TestUnknownKeyRejected(t *testing.T) {
	lis, _, _ := startTestServer(t)
	other, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	c := dialClient(t, lis, auth.NewToken(other, "intruder"))

	_, err = c.HealthCheck(context.Background(), &types.HealthCheckRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("want Unauthenticated, got %v", err)
	}
}

func TestStaleTimestampRejected(t *testing.T) {
	lis, kp, _ := startTestServer(t)

	conn, err := grpc.NewClient("passthrough:///bufnet", dialOpts(lis)...)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	raw := pb.NewHostServiceClient(conn)

	// Correctly signed, but 400s old: outside the 300s window.
	method := pb.HostService_HealthCheck_FullMethodName
	req := &pb.HealthCheckRequest{}
	payload, _ := proto.Marshal(req)
	ts := time.Now().Add(-400 * time.Second).UnixMicro()
	sig := auth.Sign(kp.PrivateKey, auth.RequestSigningMessage(method, payload, ts))
	ctx := metadata.AppendToOutgoingContext(context.Background(),
		auth.MetadataPublicKey, auth.PublicKeyToString(kp.PublicKey),
		auth.MetadataTimestamp, strconv.FormatInt(ts, 10),
		auth.MetadataSignature, auth.KeyEncoding.EncodeToString(sig),
	)
	_, err = raw.HealthCheck(ctx, req)
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("want Unauthenticated for stale timestamp, got %v", err)
	}
}

func TestStreamLogsUnauthenticated(t *testing.T) {
	lis, _, _ := startTestServer(t)
	c := dialClient(t, lis, nil)

	stream, err := c.StreamLogs(context.Background(), &types.StreamLogsRequest{UnitName: "x.service"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = stream.Recv()
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("want Unauthenticated on stream, got %v", err)
	}
}

func TestControlRequiresConfirm(t *testing.T) {
	lis, kp, _ := startTestServer(t)
	c := dialClient(t, lis, auth.NewToken(kp, "controller"))

	_, err := c.ControlUnit(context.Background(), &types.ControlUnitRequest{
		Name: "x.service", Action: types.UnitControlRestart, Confirm: false,
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("ControlUnit without confirm: want FailedPrecondition, got %v", err)
	}
	_, err = c.ControlContainer(context.Background(), &types.ControlContainerRequest{
		ContainerID: "x", Action: types.ContainerControlStop, Confirm: false,
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("ControlContainer without confirm: want FailedPrecondition, got %v", err)
	}
}

// A confirmed control on a unit that does not exist exercises the whole
// auth→confirm→exec→response path without changing any system state.
func TestControlUnitNonexistentUnit(t *testing.T) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		t.Skip("no systemctl on this machine")
	}
	lis, kp, _ := startTestServer(t)
	c := dialClient(t, lis, auth.NewToken(kp, "controller"))

	resp, err := c.ControlUnit(context.Background(), &types.ControlUnitRequest{
		Name: "s9s-nonexistent-test.service", Action: types.UnitControlStart, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Success || resp.ExitCode == 0 {
		t.Fatalf("starting a nonexistent unit must fail, got %+v", resp)
	}
}
