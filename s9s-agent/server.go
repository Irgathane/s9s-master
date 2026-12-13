package main

import (
	"context"
	"log"
	"net"
	"time"

	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/auth"
	"github.com/eneso/s9s-core/pkg/docker"
	"github.com/eneso/s9s-core/pkg/systemd"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type Server struct {
	cfg    *Config
	keys   *auth.AuthorizedKeysFile
	gs     *grpc.Server
	sysd   *SystemdService
	docker *DockerService
}

func NewServer(cfg *Config) *Server {
	keys := cfg.Keys()
	sysd := &SystemdService{
		client:  systemd.NewLocalClient(30 * time.Second),
		keys:    keys,
		streams: make(map[types.SystemdLogStream]struct{}),
	}
	// A host without a container socket still serves systemd; container RPCs
	// answer Unavailable with the socket hint instead of killing the agent.
	dockerCli, err := docker.NewLocalClient(30 * time.Second)
	if err != nil {
		log.Printf("container client unavailable: %v", err)
		dockerCli = nil
	}
	dock := &DockerService{
		client:  dockerCli,
		keys:    keys,
		streams: make(map[streamCloser]struct{}),
	}
	gs := grpc.NewServer(grpc.UnaryInterceptor(authUnaryInterceptor(keys)))
	pb.RegisterSystemdServiceServer(gs, sysd)
	pb.RegisterDockerServiceServer(gs, dock)
	pb.RegisterHostServiceServer(gs, &HostService{})
	return &Server{cfg: cfg, keys: keys, gs: gs, sysd: sysd, docker: dock}
}

func (s *Server) Serve(lis net.Listener) error {
	return s.gs.Serve(lis)
}

// Shutdown closes live log streams first — a journalctl -f never ends on its
// own, so GracefulStop alone would hang — then stops with a deadline.
func (s *Server) Shutdown(timeout time.Duration) {
	s.sysd.closeStreams()
	s.docker.closeStreams()
	done := make(chan struct{})
	go func() {
		s.gs.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		s.gs.Stop()
	}
}

func authUnaryInterceptor(keys *auth.AuthorizedKeysFile) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		msg, ok := req.(proto.Message)
		if !ok {
			return nil, status.Error(codes.Internal, "request is not a proto message")
		}
		if err := verifyRPC(ctx, info.FullMethod, msg, keys); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// verifyRPC is shared by the unary interceptor and the streaming handlers
// (a stream interceptor cannot see the request message).
func verifyRPC(ctx context.Context, method string, req proto.Message, keys *auth.AuthorizedKeysFile) error {
	md, _ := metadata.FromIncomingContext(ctx)
	payload, err := proto.Marshal(req)
	if err != nil {
		return status.Error(codes.Internal, "marshal request for auth")
	}
	if _, err := auth.VerifyRequestMetadata(md, method, payload, keys, time.Now()); err != nil {
		return status.Errorf(codes.Unauthenticated, "auth: %v", err)
	}
	return nil
}
