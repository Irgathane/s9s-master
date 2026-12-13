package main

import (
	"context"
	"io"
	"sync"
	"time"

	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/auth"
	"github.com/eneso/s9s-core/pkg/docker"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// streamCloser is what shutdown needs from any tracked stream.
type streamCloser interface {
	CloseSend() error
}

type DockerService struct {
	pb.UnimplementedDockerServiceServer
	client  *docker.LocalClient
	keys    *auth.AuthorizedKeysFile
	mu      sync.Mutex
	streams map[streamCloser]struct{}
}

func (s *DockerService) available() error {
	if s.client == nil {
		return status.Error(codes.Unavailable, "no container socket on this host (docker.sock or podman.sock); for Podman run: systemctl --user enable --now podman.socket")
	}
	return nil
}

func (s *DockerService) ListContainers(ctx context.Context, req *pb.ListContainersRequest) (*pb.ListContainersResponse, error) {
	if err := s.available(); err != nil {
		return nil, err
	}
	resp, err := s.client.ListContainers(ctx, &types.ListContainersRequest{
		Host:    localHostRef(),
		All:     req.All,
		Filters: req.Filters,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "container list: %v", err)
	}
	containers := make([]*pb.Container, len(resp.Containers))
	for i, c := range resp.Containers {
		containers[i] = toPBContainer(c)
	}
	return &pb.ListContainersResponse{Containers: containers}, nil
}

func (s *DockerService) GetContainer(ctx context.Context, req *pb.GetContainerRequest) (*pb.GetContainerResponse, error) {
	if err := s.available(); err != nil {
		return nil, err
	}
	resp, err := s.client.GetContainer(ctx, &types.GetContainerRequest{
		Host:     localHostRef(),
		IDOrName: req.IdOrName,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "container inspect: %v", err)
	}
	return &pb.GetContainerResponse{
		Container:  toPBContainer(resp.Container),
		ConfigJson: resp.ConfigJSON,
	}, nil
}

func (s *DockerService) StreamContainerLogs(req *pb.ContainerLogsRequest, stream pb.DockerService_StreamContainerLogsServer) error {
	if err := verifyRPC(stream.Context(), pb.DockerService_StreamContainerLogs_FullMethodName, req, s.keys); err != nil {
		return err
	}
	if err := s.available(); err != nil {
		return err
	}

	treq := &types.ContainerLogsRequest{
		Host:        localHostRef(),
		ContainerID: req.ContainerId,
		TailLines:   req.TailLines,
		Follow:      req.Follow,
		Timestamps:  req.Timestamps,
		Stdout:      req.Stdout,
		Stderr:      req.Stderr,
	}
	if req.TimeRange != nil {
		treq.TimeRange = &types.TimeRange{
			Start: time.UnixMicro(req.TimeRange.StartUs),
			End:   time.UnixMicro(req.TimeRange.EndUs),
		}
	}

	ls, err := s.client.StreamContainerLogs(stream.Context(), treq)
	if err != nil {
		return status.Errorf(codes.Unavailable, "container logs: %v", err)
	}
	s.track(ls)
	defer func() {
		s.untrack(ls)
		ls.CloseSend()
	}()

	for {
		resp, err := ls.Recv()
		if resp != nil {
			if sendErr := stream.Send(toPBContainerLogsResponse(resp)); sendErr != nil {
				return sendErr
			}
			if resp.StreamEnded {
				return nil
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return status.Errorf(codes.Internal, "container log stream: %v", err)
		}
	}
}

func (s *DockerService) GetContainerStats(req *pb.ContainerStatsRequest, stream pb.DockerService_GetContainerStatsServer) error {
	if err := verifyRPC(stream.Context(), pb.DockerService_GetContainerStats_FullMethodName, req, s.keys); err != nil {
		return err
	}
	if err := s.available(); err != nil {
		return err
	}

	st, err := s.client.GetContainerStats(stream.Context(), &types.ContainerStatsRequest{
		Host:        localHostRef(),
		ContainerID: req.ContainerId,
		Stream:      req.Stream,
	})
	if err != nil {
		return status.Errorf(codes.Unavailable, "container stats: %v", err)
	}
	s.track(st)
	defer func() {
		s.untrack(st)
		st.CloseSend()
	}()

	for {
		resp, err := st.Recv()
		if resp != nil {
			if sendErr := stream.Send(toPBContainerStatsResponse(resp)); sendErr != nil {
				return sendErr
			}
			if resp.StreamEnded {
				return nil
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return status.Errorf(codes.Internal, "container stats stream: %v", err)
		}
	}
}

func (s *DockerService) ControlContainer(ctx context.Context, req *pb.ControlContainerRequest) (*pb.ControlContainerResponse, error) {
	if !req.Confirm {
		return nil, status.Error(codes.FailedPrecondition, "control actions require confirm=true")
	}
	if err := s.available(); err != nil {
		return nil, err
	}
	resp, err := s.client.ControlContainer(ctx, &types.ControlContainerRequest{
		Host:        localHostRef(),
		ContainerID: req.ContainerId,
		Action:      types.ContainerControlAction(req.Action),
		Signal:      req.Signal,
		Timeout:     req.Timeout,
		Confirm:     req.Confirm,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "container control: %v", err)
	}
	return &pb.ControlContainerResponse{
		Success:  resp.Success,
		Message:  resp.Message,
		ExitCode: resp.ExitCode,
	}, nil
}

func (s *DockerService) track(ls streamCloser) {
	s.mu.Lock()
	s.streams[ls] = struct{}{}
	s.mu.Unlock()
}

func (s *DockerService) untrack(ls streamCloser) {
	s.mu.Lock()
	delete(s.streams, ls)
	s.mu.Unlock()
}

func (s *DockerService) closeStreams() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ls := range s.streams {
		ls.CloseSend()
	}
}
