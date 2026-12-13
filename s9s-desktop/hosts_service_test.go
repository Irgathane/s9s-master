package main

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/auth"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type stubHostService struct {
	pb.UnimplementedHostServiceServer
	rejectAuth bool
}

func (s *stubHostService) HealthCheck(ctx context.Context, req *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	if s.rejectAuth {
		return nil, status.Error(codes.Unauthenticated, "auth: unknown key")
	}
	return &pb.HealthCheckResponse{
		Healthy: true,
		Message: "ok",
		Info: &pb.HostInfo{
			Hostname:      "vm-web",
			Os:            "Ubuntu 26.04 LTS",
			Kernel:        "7.0.0-48-generic",
			UptimeSeconds: 3600,
			AgentVersion:  "0.1.0",
		},
	}, nil
}

func bufDialer(lis *bufconn.Listener) []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	}
}

func serviceWithStub(t *testing.T, stub *stubHostService, hosts []HostConfig) *HostsService {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	gs := grpc.NewServer()
	pb.RegisterHostServiceServer(gs, stub)
	go gs.Serve(lis)
	t.Cleanup(gs.Stop)

	kp, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	return &HostsService{
		cfg: &Config{
			Hosts:            hosts,
			DefaultAgentPort: 5999,
			token:            auth.NewToken(kp, "controller"),
		},
		timeout:  2 * time.Second,
		dialOpts: bufDialer(lis),
	}
}

func TestListHostsHealthy(t *testing.T) {
	s := serviceWithStub(t, &stubHostService{}, []HostConfig{
		{Name: "vm-web", Address: "192.168.100.10"},
	})
	got := s.ListHosts()
	if len(got) != 1 || !got[0].Healthy {
		t.Fatalf("want one healthy host, got %+v", got)
	}
	if got[0].Hostname != "vm-web" || got[0].AgentVersion != "0.1.0" || got[0].UptimeSeconds != 3600 {
		t.Errorf("info not carried: %+v", got[0])
	}
	if got[0].Address != "192.168.100.10:5999" {
		t.Errorf("address = %q", got[0].Address)
	}
}

func TestListHostsAuthRejected(t *testing.T) {
	s := serviceWithStub(t, &stubHostService{rejectAuth: true}, []HostConfig{
		{Name: "vm-web", Address: "192.168.100.10"},
	})
	got := s.ListHosts()
	if got[0].Healthy || got[0].Error == "" {
		t.Fatalf("auth rejection must surface as an error row: %+v", got[0])
	}
}

func TestListHostsUnreachable(t *testing.T) {
	kp, _ := auth.GenerateKeyPair()
	s := &HostsService{
		cfg: &Config{
			Hosts:            []HostConfig{{Name: "dead", Address: "127.0.0.1"}},
			DefaultAgentPort: 5999,
			token:            auth.NewToken(kp, "controller"),
		},
		timeout: 1 * time.Second,
		dialOpts: []grpc.DialOption{
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
				return nil, errors.New("connection refused")
			}),
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		},
	}
	got := s.ListHosts()
	if got[0].Healthy || got[0].Error == "" {
		t.Fatalf("unreachable host must be an error row, not a hang: %+v", got[0])
	}
}

func TestListHostsNoConfig(t *testing.T) {
	s := NewHostsService(filepath.Join(t.TempDir(), "missing.toml"))
	if s.ConfigError() == "" {
		t.Error("missing config must surface an error string")
	}
	if got := s.ListHosts(); got != nil {
		t.Errorf("no config must yield no rows, got %+v", got)
	}
}
