package main

import (
	"context"

	s9sgrpc "github.com/eneso/s9s-core/pkg/grpc"
	"github.com/eneso/s9s-core/pkg/types"
)

type ContainersService struct {
	client s9sgrpc.AgentClient
}

func NewContainersService(client s9sgrpc.AgentClient) *ContainersService {
	return &ContainersService{client: client}
}

func (s *ContainersService) ListContainers(ctx context.Context, host types.HostRef, all bool) ([]types.Container, error) {
	resp, err := s.client.ListContainers(ctx, &types.ListContainersRequest{
		Host: host,
		All:  all,
	})
	if err != nil {
		return nil, err
	}
	return resp.Containers, nil
}

func (s *ContainersService) GetContainer(ctx context.Context, host types.HostRef, idOrName string) (*types.GetContainerResponse, error) {
	return s.client.GetContainer(ctx, &types.GetContainerRequest{
		Host:      host,
		IDOrName:  idOrName,
	})
}

func (s *ContainersService) StreamContainerLogs(ctx context.Context, host types.HostRef, containerID string, follow bool, tailLines int32) (types.DockerLogStream, error) {
	return s.client.StreamContainerLogs(ctx, &types.ContainerLogsRequest{
		Host:        host,
		ContainerID: containerID,
		Follow:      follow,
		TailLines:   tailLines,
		Stdout:      true,
		Stderr:      true,
	})
}

func (s *ContainersService) GetContainerStats(ctx context.Context, host types.HostRef, containerID string, stream bool) (types.DockerStatsStream, error) {
	return s.client.GetContainerStats(ctx, &types.ContainerStatsRequest{
		Host:        host,
		ContainerID: containerID,
		Stream:      stream,
	})
}

func (s *ContainersService) ControlContainer(ctx context.Context, host types.HostRef, containerID string, action types.ContainerControlAction, confirm bool) (*types.ControlContainerResponse, error) {
	return s.client.ControlContainer(ctx, &types.ControlContainerRequest{
		Host:        host,
		ContainerID: containerID,
		Action:      action,
		Confirm:     confirm,
	})
}