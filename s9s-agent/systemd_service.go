package main

import (
	"context"
	"io"
	"sync"
	"time"

	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/auth"
	"github.com/eneso/s9s-core/pkg/systemd"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SystemdService struct {
	pb.UnimplementedSystemdServiceServer
	client  *systemd.LocalClient
	keys    *auth.AuthorizedKeysFile
	mu      sync.Mutex
	streams map[types.SystemdLogStream]struct{}
}

func (s *SystemdService) ListUnits(ctx context.Context, req *pb.ListUnitsRequest) (*pb.ListUnitsResponse, error) {
	resp, err := s.client.ListUnits(ctx, &types.ListUnitsRequest{
		Host:   localHostRef(),
		All:    req.All,
		Types:  req.Types,
		States: req.States,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "systemctl: %v", err)
	}
	units := make([]*pb.Unit, len(resp.Units))
	for i, u := range resp.Units {
		units[i] = toPBUnit(u)
	}
	return &pb.ListUnitsResponse{Units: units}, nil
}

func (s *SystemdService) GetUnit(ctx context.Context, req *pb.GetUnitRequest) (*pb.GetUnitResponse, error) {
	resp, err := s.client.GetUnit(ctx, &types.GetUnitRequest{
		Host: localHostRef(),
		Name: req.Name,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "systemctl: %v", err)
	}
	return &pb.GetUnitResponse{
		Unit:            toPBUnit(resp.Unit),
		UnitFileContent: resp.UnitFileContent,
	}, nil
}

func (s *SystemdService) ControlUnit(ctx context.Context, req *pb.ControlUnitRequest) (*pb.ControlUnitResponse, error) {
	if !req.Confirm {
		return nil, status.Error(codes.FailedPrecondition, "control actions require confirm=true")
	}
	resp, err := s.client.ControlUnit(ctx, &types.ControlUnitRequest{
		Host:    localHostRef(),
		Name:    req.Name,
		Action:  types.UnitControlAction(req.Action),
		Confirm: req.Confirm,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "systemctl: %v", err)
	}
	return &pb.ControlUnitResponse{
		Success:  resp.Success,
		Message:  resp.Message,
		ExitCode: resp.ExitCode,
	}, nil
}

func (s *SystemdService) StreamLogs(req *pb.StreamLogsRequest, stream pb.SystemdService_StreamLogsServer) error {
	if err := verifyRPC(stream.Context(), pb.SystemdService_StreamLogs_FullMethodName, req, s.keys); err != nil {
		return err
	}

	treq := &types.StreamLogsRequest{
		Host:       localHostRef(),
		UnitName:   req.UnitName,
		TailLines:  req.TailLines,
		Follow:     req.Follow,
		Priorities: req.Priorities,
	}
	if req.TimeRange != nil {
		treq.TimeRange = &types.TimeRange{
			Start: time.UnixMicro(req.TimeRange.StartUs),
			End:   time.UnixMicro(req.TimeRange.EndUs),
		}
	}

	ls, err := s.client.StreamLogs(stream.Context(), treq)
	if err != nil {
		return status.Errorf(codes.Unavailable, "journalctl: %v", err)
	}
	s.track(ls)
	defer func() {
		s.untrack(ls)
		ls.CloseSend()
	}()

	for {
		resp, err := ls.Recv()
		if resp != nil {
			if sendErr := stream.Send(toPBStreamLogsResponse(resp)); sendErr != nil {
				return sendErr // client gone; deferred CloseSend kills journalctl
			}
			if resp.StreamEnded {
				return nil
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return status.Errorf(codes.Internal, "log stream: %v", err)
		}
	}
}

func (s *SystemdService) track(ls types.SystemdLogStream) {
	s.mu.Lock()
	s.streams[ls] = struct{}{}
	s.mu.Unlock()
}

func (s *SystemdService) untrack(ls types.SystemdLogStream) {
	s.mu.Lock()
	delete(s.streams, ls)
	s.mu.Unlock()
}

func (s *SystemdService) closeStreams() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ls := range s.streams {
		ls.CloseSend()
	}
}
