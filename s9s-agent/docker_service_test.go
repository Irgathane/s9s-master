package main

import (
	"context"
	"testing"

	"github.com/eneso/s9s-core/pkg/auth"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDockerRPCsUnauthenticated(t *testing.T) {
	lis, _, _ := startTestServer(t)
	c := dialClient(t, lis, nil)

	_, err := c.ListContainers(context.Background(), &types.ListContainersRequest{All: true})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("ListContainers without auth: want Unauthenticated, got %v", err)
	}
	_, err = c.GetContainer(context.Background(), &types.GetContainerRequest{IDOrName: "x"})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("GetContainer without auth: want Unauthenticated, got %v", err)
	}
}

// A host without a container socket must still serve; container RPCs answer
// Unavailable with the socket hint, not a crash.
func TestDockerRPCsNoSocket(t *testing.T) {
	lis, kp, srv := startTestServer(t)
	srv.docker.client = nil
	c := dialClient(t, lis, auth.NewToken(kp, "controller"))

	_, err := c.ListContainers(context.Background(), &types.ListContainersRequest{All: true})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("want Unavailable without socket, got %v", err)
	}
	_, err = c.ControlContainer(context.Background(), &types.ControlContainerRequest{
		ContainerID: "x", Action: types.ContainerControlStart, Confirm: true,
	})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("control without socket: want Unavailable, got %v", err)
	}
}
