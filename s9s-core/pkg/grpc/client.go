package grpc

import (
	"context"
	"fmt"
	"time"

	pb "github.com/eneso/s9s-core/gen/proto"
	"github.com/eneso/s9s-core/pkg/auth"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
)

// ============================================================
// Client Interfaces (for dependency injection / testing)
// ============================================================

type SystemdClient interface {
	ListUnits(ctx context.Context, req *types.ListUnitsRequest) (*types.ListUnitsResponse, error)
	GetUnit(ctx context.Context, req *types.GetUnitRequest) (*types.GetUnitResponse, error)
	ControlUnit(ctx context.Context, req *types.ControlUnitRequest) (*types.ControlUnitResponse, error)
	StreamLogs(ctx context.Context, req *types.StreamLogsRequest) (types.SystemdLogStream, error)
	Close() error
}

type DockerClient interface {
	ListContainers(ctx context.Context, req *types.ListContainersRequest) (*types.ListContainersResponse, error)
	GetContainer(ctx context.Context, req *types.GetContainerRequest) (*types.GetContainerResponse, error)
	StreamContainerLogs(ctx context.Context, req *types.ContainerLogsRequest) (types.DockerLogStream, error)
	GetContainerStats(ctx context.Context, req *types.ContainerStatsRequest) (types.DockerStatsStream, error)
	ControlContainer(ctx context.Context, req *types.ControlContainerRequest) (*types.ControlContainerResponse, error)
	Close() error
}

type HostClient interface {
	HealthCheck(ctx context.Context, req *types.HealthCheckRequest) (*types.HealthCheckResponse, error)
	GetHostInfo(ctx context.Context, req *types.HealthCheckRequest) (*types.HostInfo, error)
	Close() error
}

// Combined client for convenience
type AgentClient interface {
	SystemdClient
	DockerClient
	HostClient
}

// ============================================================
// gRPC Client Implementation
// ============================================================

type grpcClient struct {
	conn    *grpc.ClientConn
	token   *auth.Token
	systemd pb.SystemdServiceClient
	docker  pb.DockerServiceClient
	host    pb.HostServiceClient
}

func NewClient(target string, opts ...grpc.DialOption) (AgentClient, error) {
	defaultOpts := []grpc.DialOption{
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(16 * 1024 * 1024)),
		grpc.WithDefaultCallOptions(grpc.MaxCallSendMsgSize(16 * 1024 * 1024)),
		// Plaintext per the v2 spec (isolated bridge, signed requests); newer
		// grpc requires this explicitly. Caller opts come last, so a future
		// TLS credentials option overrides it.
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	}
	opts = append(defaultOpts, opts...)

	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, err
	}

	return &grpcClient{
		conn:    conn,
		systemd: pb.NewSystemdServiceClient(conn),
		docker:  pb.NewDockerServiceClient(conn),
		host:    pb.NewHostServiceClient(conn),
	}, nil
}

// NewClientWithToken is NewClient plus per-request signing: every RPC carries
// the public key, a µs timestamp and an Ed25519 signature (v2 spec auth).
func NewClientWithToken(target string, token *auth.Token, opts ...grpc.DialOption) (AgentClient, error) {
	c, err := NewClient(target, opts...)
	if err != nil {
		return nil, err
	}
	c.(*grpcClient).token = token
	return c, nil
}

// authCtx attaches signed metadata when a token is configured; without one
// the context passes through unchanged (agent will reject unauthenticated RPCs).
func (c *grpcClient) authCtx(ctx context.Context, method string, req proto.Message) (context.Context, error) {
	if c.token == nil {
		return ctx, nil
	}
	payload, err := proto.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request for signing: %w", err)
	}
	md, err := auth.BuildRequestMetadata(c.token, method, payload)
	if err != nil {
		return nil, err
	}
	for k, v := range md {
		ctx = metadata.AppendToOutgoingContext(ctx, k, v)
	}
	return ctx, nil
}

func (c *grpcClient) ListUnits(ctx context.Context, req *types.ListUnitsRequest) (*types.ListUnitsResponse, error) {
	pbReq := toPBListUnitsRequest(req)
	ctx, err := c.authCtx(ctx, pb.SystemdService_ListUnits_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	pbResp, err := c.systemd.ListUnits(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return fromPBListUnitsResponse(pbResp), nil
}

func (c *grpcClient) GetUnit(ctx context.Context, req *types.GetUnitRequest) (*types.GetUnitResponse, error) {
	pbReq := toPBGetUnitRequest(req)
	ctx, err := c.authCtx(ctx, pb.SystemdService_GetUnit_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	pbResp, err := c.systemd.GetUnit(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return fromPBGetUnitResponse(pbResp), nil
}

func (c *grpcClient) ControlUnit(ctx context.Context, req *types.ControlUnitRequest) (*types.ControlUnitResponse, error) {
	pbReq := toPBControlUnitRequest(req)
	ctx, err := c.authCtx(ctx, pb.SystemdService_ControlUnit_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	pbResp, err := c.systemd.ControlUnit(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return fromPBControlUnitResponse(pbResp), nil
}

func (c *grpcClient) StreamLogs(ctx context.Context, req *types.StreamLogsRequest) (types.SystemdLogStream, error) {
	pbReq := toPBStreamLogsRequest(req)
	ctx, err := c.authCtx(ctx, pb.SystemdService_StreamLogs_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	stream, err := c.systemd.StreamLogs(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return &grpcSystemdLogStream{stream: stream}, nil
}

func (c *grpcClient) ListContainers(ctx context.Context, req *types.ListContainersRequest) (*types.ListContainersResponse, error) {
	pbReq := toPBListContainersRequest(req)
	ctx, err := c.authCtx(ctx, pb.DockerService_ListContainers_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	pbResp, err := c.docker.ListContainers(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return fromPBListContainersResponse(pbResp), nil
}

func (c *grpcClient) GetContainer(ctx context.Context, req *types.GetContainerRequest) (*types.GetContainerResponse, error) {
	pbReq := toPBGetContainerRequest(req)
	ctx, err := c.authCtx(ctx, pb.DockerService_GetContainer_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	pbResp, err := c.docker.GetContainer(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return fromPBGetContainerResponse(pbResp), nil
}

func (c *grpcClient) StreamContainerLogs(ctx context.Context, req *types.ContainerLogsRequest) (types.DockerLogStream, error) {
	pbReq := toPBContainerLogsRequest(req)
	ctx, err := c.authCtx(ctx, pb.DockerService_StreamContainerLogs_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	stream, err := c.docker.StreamContainerLogs(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return &grpcDockerLogStream{stream: stream}, nil
}

func (c *grpcClient) GetContainerStats(ctx context.Context, req *types.ContainerStatsRequest) (types.DockerStatsStream, error) {
	pbReq := toPBContainerStatsRequest(req)
	ctx, err := c.authCtx(ctx, pb.DockerService_GetContainerStats_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	stream, err := c.docker.GetContainerStats(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return &grpcDockerStatsStream{stream: stream}, nil
}

func (c *grpcClient) ControlContainer(ctx context.Context, req *types.ControlContainerRequest) (*types.ControlContainerResponse, error) {
	pbReq := toPBControlContainerRequest(req)
	ctx, err := c.authCtx(ctx, pb.DockerService_ControlContainer_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	pbResp, err := c.docker.ControlContainer(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return fromPBControlContainerResponse(pbResp), nil
}

func (c *grpcClient) HealthCheck(ctx context.Context, req *types.HealthCheckRequest) (*types.HealthCheckResponse, error) {
	pbReq := toPBHealthCheckRequest(req)
	ctx, err := c.authCtx(ctx, pb.HostService_HealthCheck_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	pbResp, err := c.host.HealthCheck(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	return fromPBHealthCheckResponse(pbResp), nil
}

func (c *grpcClient) GetHostInfo(ctx context.Context, req *types.HealthCheckRequest) (*types.HostInfo, error) {
	pbReq := toPBHealthCheckRequest(req)
	ctx, err := c.authCtx(ctx, pb.HostService_GetHostInfo_FullMethodName, pbReq)
	if err != nil {
		return nil, err
	}
	pbResp, err := c.host.GetHostInfo(ctx, pbReq)
	if err != nil {
		return nil, err
	}
	info := fromPBHostInfo(pbResp)
	return &info, nil
}

func (c *grpcClient) Close() error {
	return c.conn.Close()
}

// ============================================================
// Stream Wrappers
// ============================================================

type grpcSystemdLogStream struct {
	stream pb.SystemdService_StreamLogsClient
}

func (s *grpcSystemdLogStream) Recv() (*types.StreamLogsResponse, error) {
	pbResp, err := s.stream.Recv()
	if err != nil {
		return nil, err
	}
	return fromPBStreamLogsResponse(pbResp), nil
}

func (s *grpcSystemdLogStream) Context() context.Context {
	return s.stream.Context()
}

func (s *grpcSystemdLogStream) CloseSend() error {
	return s.stream.CloseSend()
}

type grpcDockerLogStream struct {
	stream pb.DockerService_StreamContainerLogsClient
}

func (s *grpcDockerLogStream) Recv() (*types.ContainerLogsResponse, error) {
	pbResp, err := s.stream.Recv()
	if err != nil {
		return nil, err
	}
	return fromPBContainerLogsResponse(pbResp), nil
}

func (s *grpcDockerLogStream) Context() context.Context {
	return s.stream.Context()
}

func (s *grpcDockerLogStream) CloseSend() error {
	return s.stream.CloseSend()
}

type grpcDockerStatsStream struct {
	stream pb.DockerService_GetContainerStatsClient
}

func (s *grpcDockerStatsStream) Recv() (*types.ContainerStatsResponse, error) {
	pbResp, err := s.stream.Recv()
	if err != nil {
		return nil, err
	}
	return fromPBContainerStatsResponse(pbResp), nil
}

func (s *grpcDockerStatsStream) Context() context.Context {
	return s.stream.Context()
}

func (s *grpcDockerStatsStream) CloseSend() error {
	return s.stream.CloseSend()
}

// ============================================================
// Conversion Functions (protobuf <-> internal types)
// ============================================================

func toPBListUnitsRequest(req *types.ListUnitsRequest) *pb.ListUnitsRequest {
	return &pb.ListUnitsRequest{
		Host:   toPBHostRef(req.Host),
		All:    req.All,
		Types:  req.Types,
		States: req.States,
	}
}

func fromPBListUnitsResponse(resp *pb.ListUnitsResponse) *types.ListUnitsResponse {
	units := make([]types.Unit, len(resp.Units))
	for i, u := range resp.Units {
		units[i] = fromPBUnit(u)
	}
	return &types.ListUnitsResponse{Units: units}
}

func toPBGetUnitRequest(req *types.GetUnitRequest) *pb.GetUnitRequest {
	return &pb.GetUnitRequest{
		Host: toPBHostRef(req.Host),
		Name: req.Name,
	}
}

func fromPBGetUnitResponse(resp *pb.GetUnitResponse) *types.GetUnitResponse {
	return &types.GetUnitResponse{
		Unit:            fromPBUnit(resp.Unit),
		UnitFileContent: resp.UnitFileContent,
	}
}

func toPBControlUnitRequest(req *types.ControlUnitRequest) *pb.ControlUnitRequest {
	return &pb.ControlUnitRequest{
		Host:    toPBHostRef(req.Host),
		Name:    req.Name,
		Action:  pb.UnitControlAction(req.Action),
		Confirm: req.Confirm,
	}
}

func fromPBControlUnitResponse(resp *pb.ControlUnitResponse) *types.ControlUnitResponse {
	return &types.ControlUnitResponse{
		Success:  resp.Success,
		Message:  resp.Message,
		ExitCode: resp.ExitCode,
	}
}

func toPBStreamLogsRequest(req *types.StreamLogsRequest) *pb.StreamLogsRequest {
	var tr *pb.TimeRange
	if req.TimeRange != nil {
		tr = &pb.TimeRange{
			StartUs: req.TimeRange.Start.UnixMicro(),
			EndUs:   req.TimeRange.End.UnixMicro(),
		}
	}
	return &pb.StreamLogsRequest{
		Host:       toPBHostRef(req.Host),
		UnitName:   req.UnitName,
		TailLines:  req.TailLines,
		Follow:     req.Follow,
		TimeRange:  tr,
		Priorities: req.Priorities,
	}
}

func fromPBStreamLogsResponse(resp *pb.StreamLogsResponse) *types.StreamLogsResponse {
	var entry *types.LogEntry
	if resp.Entry != nil {
		entry = fromPBLogEntry(resp.Entry)
	}
	return &types.StreamLogsResponse{
		Entry:       entry,
		IsTail:      resp.IsTail,
		StreamEnded: resp.StreamEnded,
		EndReason:   resp.EndReason,
	}
}

func fromPBLogEntry(entry *pb.LogEntry) *types.LogEntry {
	fields := make(map[string]string, len(entry.Fields))
	for k, v := range entry.Fields {
		fields[k] = v
	}
	return &types.LogEntry{
		Timestamp:        time.UnixMicro(entry.TimestampUs),
		Message:          entry.Message,
		Priority:         entry.Priority,
		UnitName:         entry.UnitName,
		SyslogIdentifier: entry.SyslogIdentifier,
		Fields:           fields,
	}
}

func toPBHostRef(h types.HostRef) *pb.HostRef {
	return &pb.HostRef{
		Name:      h.Name,
		Address:   h.Address,
		AgentPort: h.AgentPort,
	}
}

func fromPBHostRef(host *pb.HostRef) types.HostRef {
	if host == nil {
		return types.HostRef{}
	}
	return types.HostRef{
		Name:      host.Name,
		Address:   host.Address,
		AgentPort: host.AgentPort,
	}
}

func fromPBUnit(unit *pb.Unit) types.Unit {
	if unit == nil {
		return types.Unit{}
	}
	props := make(map[string]string, len(unit.Properties))
	for k, v := range unit.Properties {
		props[k] = v
	}
	return types.Unit{
		Name:         unit.Name,
		Description:  unit.Description,
		LoadState:    types.UnitLoadState(unit.LoadState),
		ActiveState:  types.UnitActiveState(unit.ActiveState),
		SubState:     types.UnitSubState(unit.SubState),
		MainPID:      unit.MainPid,
		FragmentPath: unit.FragmentPath,
		Properties:   props,
		Host:         fromPBHostRef(unit.Host),
	}
}

// Docker conversions
func toPBListContainersRequest(req *types.ListContainersRequest) *pb.ListContainersRequest {
	return &pb.ListContainersRequest{
		Host:    toPBHostRef(req.Host),
		All:     req.All,
		Filters: req.Filters,
	}
}

func fromPBListContainersResponse(resp *pb.ListContainersResponse) *types.ListContainersResponse {
	containers := make([]types.Container, len(resp.Containers))
	for i, c := range resp.Containers {
		containers[i] = fromPBContainer(c)
	}
	return &types.ListContainersResponse{Containers: containers}
}

func toPBGetContainerRequest(req *types.GetContainerRequest) *pb.GetContainerRequest {
	return &pb.GetContainerRequest{
		Host:     toPBHostRef(req.Host),
		IdOrName: req.IDOrName,
	}
}

func fromPBGetContainerResponse(resp *pb.GetContainerResponse) *types.GetContainerResponse {
	return &types.GetContainerResponse{
		Container:  fromPBContainer(resp.Container),
		ConfigJSON: resp.ConfigJson,
	}
}

func toPBContainerLogsRequest(req *types.ContainerLogsRequest) *pb.ContainerLogsRequest {
	var tr *pb.TimeRange
	if req.TimeRange != nil {
		tr = &pb.TimeRange{
			StartUs: req.TimeRange.Start.UnixMicro(),
			EndUs:   req.TimeRange.End.UnixMicro(),
		}
	}
	return &pb.ContainerLogsRequest{
		Host:        toPBHostRef(req.Host),
		ContainerId: req.ContainerID,
		TailLines:   req.TailLines,
		Follow:      req.Follow,
		Timestamps:  req.Timestamps,
		TimeRange:   tr,
		Stdout:      req.Stdout,
		Stderr:      req.Stderr,
	}
}

func fromPBContainerLogsResponse(resp *pb.ContainerLogsResponse) *types.ContainerLogsResponse {
	var entry *types.ContainerLogEntry
	if resp.Entry != nil {
		entry = fromPBContainerLogEntry(resp.Entry)
	}
	return &types.ContainerLogsResponse{
		Entry:       entry,
		IsTail:      resp.IsTail,
		StreamEnded: resp.StreamEnded,
		EndReason:   resp.EndReason,
	}
}

func fromPBContainerLogEntry(entry *pb.ContainerLogEntry) *types.ContainerLogEntry {
	return &types.ContainerLogEntry{
		Timestamp: time.UnixMicro(entry.TimestampUs),
		Message:   entry.Message,
		IsStdout:  entry.IsStdout,
		IsStderr:  entry.IsStderr,
	}
}

func toPBContainerStatsRequest(req *types.ContainerStatsRequest) *pb.ContainerStatsRequest {
	return &pb.ContainerStatsRequest{
		Host:        toPBHostRef(req.Host),
		ContainerId: req.ContainerID,
		Stream:      req.Stream,
	}
}

func fromPBContainerStatsResponse(resp *pb.ContainerStatsResponse) *types.ContainerStatsResponse {
	var stats *types.ContainerStats
	if resp.Stats != nil {
		stats = fromPBContainerStats(resp.Stats)
	}
	return &types.ContainerStatsResponse{
		Stats:       stats,
		StreamEnded: resp.StreamEnded,
	}
}

func fromPBContainerStats(stats *pb.ContainerStats) *types.ContainerStats {
	return &types.ContainerStats{
		ContainerID:     stats.ContainerId,
		Timestamp:       time.UnixMicro(stats.TimestampUs),
		CPUTotalUsage:   stats.CpuTotalUsage,
		CPUSystemUsage:  stats.CpuSystemUsage,
		CPUOnlineCPUs:   stats.CpuOnlineCpus,
		MemoryUsage:     stats.MemoryUsage,
		MemoryLimit:     stats.MemoryLimit,
		MemoryMaxUsage:  stats.MemoryMaxUsage,
		NetworkRxBytes:  stats.NetworkRxBytes,
		NetworkTxBytes:  stats.NetworkTxBytes,
		BlockReadBytes:  stats.BlockReadBytes,
		BlockWriteBytes: stats.BlockWriteBytes,
		PIDsCurrent:     stats.PidsCurrent,
	}
}

func toPBControlContainerRequest(req *types.ControlContainerRequest) *pb.ControlContainerRequest {
	return &pb.ControlContainerRequest{
		Host:        toPBHostRef(req.Host),
		ContainerId: req.ContainerID,
		Action:      pb.ContainerControlAction(req.Action),
		Signal:      req.Signal,
		Timeout:     req.Timeout,
		Confirm:     req.Confirm,
	}
}

func fromPBControlContainerResponse(resp *pb.ControlContainerResponse) *types.ControlContainerResponse {
	return &types.ControlContainerResponse{
		Success:  resp.Success,
		Message:  resp.Message,
		ExitCode: resp.ExitCode,
	}
}

func fromPBContainer(ctr *pb.Container) types.Container {
	if ctr == nil {
		return types.Container{}
	}
	labels := make(map[string]string, len(ctr.Labels))
	for k, v := range ctr.Labels {
		labels[k] = v
	}
	ports := make(map[string]string, len(ctr.Ports))
	for k, v := range ctr.Ports {
		ports[k] = v
	}
	return types.Container{
		ID:         ctr.Id,
		Name:       ctr.Name,
		Image:      ctr.Image,
		ImageID:    ctr.ImageId,
		State:      types.ContainerState(ctr.State),
		Status:     ctr.Status,
		Labels:     labels,
		Ports:      ports,
		CreatedAt:  time.Unix(ctr.CreatedAt, 0),
		StartedAt:  time.Unix(ctr.StartedAt, 0),
		FinishedAt: time.Unix(ctr.FinishedAt, 0),
		Host:       fromPBHostRef(ctr.Host),
	}
}

// Host conversions
func toPBHealthCheckRequest(req *types.HealthCheckRequest) *pb.HealthCheckRequest {
	return &pb.HealthCheckRequest{
		Host: toPBHostRef(req.Host),
	}
}

func fromPBHealthCheckResponse(resp *pb.HealthCheckResponse) *types.HealthCheckResponse {
	return &types.HealthCheckResponse{
		Healthy: resp.Healthy,
		Message: resp.Message,
		Info:    fromPBHostInfo(resp.Info),
	}
}

func fromPBHostInfo(info *pb.HostInfo) types.HostInfo {
	if info == nil {
		return types.HostInfo{}
	}
	return types.HostInfo{
		Host:             fromPBHostRef(info.Host),
		Hostname:         info.Hostname,
		OS:               info.Os,
		Kernel:           info.Kernel,
		Arch:             info.Arch,
		UptimeSeconds:    info.UptimeSeconds,
		AgentConnected:   info.AgentConnected,
		AgentVersion:     info.AgentVersion,
		CPUPercent:       info.GetCpuPercent(),
		MemoryPercent:    info.GetMemoryPercent(),
		DiskTotalBytes:   info.GetDiskTotalBytes(),
		DiskUsedBytes:    info.GetDiskUsedBytes(),
		DiskFreeBytes:    info.GetDiskFreeBytes(),
		NetRxBytesPerSec: info.GetNetRxBytesPerSec(),
		NetTxBytesPerSec: info.GetNetTxBytesPerSec(),
		DockerAvailable:  info.GetDockerAvailable(),
	}
}
