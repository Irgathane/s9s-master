package main

import (
	"context"
	"time"

	s9sgrpc "github.com/eneso/s9s-core/pkg/grpc"
	"github.com/eneso/s9s-core/pkg/types"
)

type UnitsService struct {
	client s9sgrpc.AgentClient
}

func NewUnitsService(client s9sgrpc.AgentClient) *UnitsService {
	return &UnitsService{client: client}
}

func (s *UnitsService) ListUnits(ctx context.Context, host types.HostRef, all bool) ([]types.Unit, error) {
	resp, err := s.client.ListUnits(ctx, &types.ListUnitsRequest{
		Host: host,
		All:  all,
	})
	if err != nil {
		return nil, err
	}
	return resp.Units, nil
}

func (s *UnitsService) GetUnit(ctx context.Context, host types.HostRef, name string) (*types.GetUnitResponse, error) {
	return s.client.GetUnit(ctx, &types.GetUnitRequest{
		Host: host,
		Name: name,
	})
}

func (s *UnitsService) StreamLogs(ctx context.Context, host types.HostRef, unitName string, follow bool, tailLines int32, priorities []int32) (types.SystemdLogStream, error) {
	return s.client.StreamLogs(ctx, &types.StreamLogsRequest{
		Host:       host,
		UnitName:   unitName,
		Follow:     follow,
		TailLines:  tailLines,
		Priorities: priorities,
	})
}

func (s *UnitsService) ControlUnit(ctx context.Context, host types.HostRef, name string, action types.UnitControlAction, confirm bool) (*types.ControlUnitResponse, error) {
	return s.client.ControlUnit(ctx, &types.ControlUnitRequest{
		Host:    host,
		Name:    name,
		Action:  action,
		Confirm: confirm,
	})
}

const DefaultStreamTimeout = 30 * time.Second
