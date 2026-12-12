package docker

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/client"

	"github.com/eneso/s9s-core/pkg/types"
)

// ============================================================
// Local Docker Client (used by agent on VM)
// Works against Docker or Podman's Docker-compatible socket.
// ============================================================

type LocalClient struct {
	cli     *client.Client
	timeout time.Duration
}

func NewLocalClient(timeout time.Duration) (*LocalClient, error) {
	opts := []client.Opt{client.FromEnv, client.WithAPIVersionNegotiation()}
	if os.Getenv("DOCKER_HOST") == "" {
		host, err := detectSocket()
		if err != nil {
			return nil, err
		}
		opts = append(opts, client.WithHost(host))
	}

	cli, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}

	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &LocalClient{cli: cli, timeout: timeout}, nil
}

// detectSocket finds a Docker or Podman socket. Podman's rootless socket only
// exists after `systemctl --user enable --now podman.socket`.
func detectSocket() (string, error) {
	candidates := []string{"/var/run/docker.sock"}
	if xrd := os.Getenv("XDG_RUNTIME_DIR"); xrd != "" {
		candidates = append(candidates, xrd+"/podman/podman.sock")
	}
	candidates = append(candidates, "/run/podman/podman.sock")
	for _, p := range candidates {
		if fi, err := os.Stat(p); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return "unix://" + p, nil
		}
	}
	return "", fmt.Errorf("no container socket found (docker.sock or podman.sock); for Podman run: systemctl --user enable --now podman.socket")
}

func (c *LocalClient) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, c.timeout)
}

// ListContainers implements types.DockerClient
func (c *LocalClient) ListContainers(ctx context.Context, req *types.ListContainersRequest) (*types.ListContainersResponse, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	args := filters.NewArgs()
	for k, v := range req.Filters {
		args.Add(k, v)
	}

	containers, err := c.cli.ContainerList(ctx, container.ListOptions{
		All:     req.All,
		Filters: args,
	})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}

	result := make([]types.Container, 0, len(containers))
	for _, ctr := range containers {
		result = append(result, containerToType(ctr, req.Host))
	}

	return &types.ListContainersResponse{Containers: result}, nil
}

func containerToType(ctr container.Summary, host types.HostRef) types.Container {
	ports := make(map[string]string)
	for _, p := range ctr.Ports {
		if p.PublicPort != 0 {
			key := fmt.Sprintf("%d/%s", p.PublicPort, p.Type)
			val := fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
			if p.IP != "" {
				key = p.IP + ":" + key
			}
			ports[key] = val
		}
	}

	return types.Container{
		ID:        shortID(ctr.ID),
		Name:      firstName(ctr.Names),
		Image:     ctr.Image,
		ImageID:   shortID(ctr.ImageID),
		State:     parseContainerState(ctr.State),
		Status:    ctr.Status,
		Labels:    ctr.Labels,
		Ports:     ports,
		CreatedAt: time.Unix(ctr.Created, 0),
		Host:      host,
	}
}

// shortID truncates without panicking on short or empty IDs (Podman).
func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func firstName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.TrimPrefix(names[0], "/")
}

func parseContainerState(s string) types.ContainerState {
	switch s {
	case "created":
		return types.ContainerStateCreated
	case "running":
		return types.ContainerStateRunning
	case "paused":
		return types.ContainerStatePaused
	case "restarting":
		return types.ContainerStateRestarting
	case "exited":
		return types.ContainerStateExited
	case "dead":
		return types.ContainerStateDead
	case "removing":
		return types.ContainerStateRemoving
	default:
		return types.ContainerStateUnspecified
	}
}

// GetContainer implements types.DockerClient
func (c *LocalClient) GetContainer(ctx context.Context, req *types.GetContainerRequest) (*types.GetContainerResponse, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	ctr, err := c.cli.ContainerInspect(ctx, req.IDOrName)
	if err != nil {
		return nil, fmt.Errorf("inspect container: %w", err)
	}

	configJSON, _ := json.MarshalIndent(ctr, "", "  ")

	return &types.GetContainerResponse{
		Container:  inspectToType(ctr, req.Host),
		ConfigJSON: string(configJSON),
	}, nil
}

func inspectToType(ctr container.InspectResponse, host types.HostRef) types.Container {
	out := types.Container{
		ID:    shortID(ctr.ID),
		Name:  strings.TrimPrefix(ctr.Name, "/"),
		Image: ctr.Image,
		Host:  host,
	}

	if ctr.Config != nil {
		out.Image = ctr.Config.Image
		out.Labels = ctr.Config.Labels
	}
	if ctr.State != nil {
		out.State = parseContainerState(ctr.State.Status)
		out.Status = ctr.State.Status
		out.StartedAt, _ = time.Parse(time.RFC3339Nano, ctr.State.StartedAt)
		out.FinishedAt, _ = time.Parse(time.RFC3339Nano, ctr.State.FinishedAt)
	}
	out.CreatedAt, _ = time.Parse(time.RFC3339Nano, ctr.Created)

	ports := make(map[string]string)
	if ctr.NetworkSettings != nil {
		for port, bindings := range ctr.NetworkSettings.Ports {
			for _, b := range bindings {
				key := fmt.Sprintf("%s/%s", b.HostPort, port.Proto())
				val := fmt.Sprintf("%d/%s", port.Int(), port.Proto())
				if b.HostIP != "" {
					key = b.HostIP + ":" + key
				}
				ports[key] = val
			}
		}
	}
	out.Ports = ports

	return out
}

// StreamContainerLogs implements types.DockerClient
func (c *LocalClient) StreamContainerLogs(ctx context.Context, req *types.ContainerLogsRequest) (types.DockerLogStream, error) {
	options := container.LogsOptions{
		ShowStdout: req.Stdout,
		ShowStderr: req.Stderr,
		Follow:     req.Follow,
		Timestamps: req.Timestamps,
		Tail:       strconv.Itoa(int(req.TailLines)),
	}

	if req.TimeRange != nil {
		if !req.TimeRange.Start.IsZero() {
			options.Since = req.TimeRange.Start.Format(time.RFC3339Nano)
		}
		if !req.TimeRange.End.IsZero() {
			options.Until = req.TimeRange.End.Format(time.RFC3339Nano)
		}
	}

	// TTY containers produce a raw byte stream; non-TTY streams are framed
	// with an 8-byte header per message. The framing differs, so ask first.
	inspectCtx, inspectCancel := c.withTimeout(ctx)
	ctr, err := c.cli.ContainerInspect(inspectCtx, req.ContainerID)
	inspectCancel()
	if err != nil {
		return nil, fmt.Errorf("inspect container: %w", err)
	}
	tty := ctr.Config != nil && ctr.Config.Tty

	// No call timeout on the stream itself: a follow stream lives until closed.
	ctx, cancel := context.WithCancel(ctx)
	stream, err := c.cli.ContainerLogs(ctx, req.ContainerID, options)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("container logs: %w", err)
	}

	s := &localDockerLogStream{
		stream:     stream,
		cancel:     cancel,
		ctx:        ctx,
		tty:        tty,
		timestamps: req.Timestamps,
		tailLeft:   int(req.TailLines),
	}
	if tty {
		s.scanner = bufio.NewScanner(stream)
		s.scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	}
	return s, nil
}

type localDockerLogStream struct {
	stream     io.ReadCloser
	cancel     context.CancelFunc
	scanner    *bufio.Scanner
	ctx        context.Context
	tty        bool
	timestamps bool
	tailLeft   int
	ended      bool
	reason     string
}

func (s *localDockerLogStream) Recv() (*types.ContainerLogsResponse, error) {
	if s.ended {
		return &types.ContainerLogsResponse{StreamEnded: true, EndReason: s.reason}, io.EOF
	}

	var payload []byte
	var streamType byte = 1
	if s.tty {
		if !s.scanner.Scan() {
			s.end(s.scanner.Err())
			return &types.ContainerLogsResponse{StreamEnded: true, EndReason: s.reason}, io.EOF
		}
		payload = s.scanner.Bytes()
	} else {
		// Docker frames: [stream_type(1), reserved(3), size(4 big-endian)]
		var hdr [8]byte
		if _, err := io.ReadFull(s.stream, hdr[:]); err != nil {
			s.end(err)
			return &types.ContainerLogsResponse{StreamEnded: true, EndReason: s.reason}, io.EOF
		}
		streamType = hdr[0]
		payload = make([]byte, binary.BigEndian.Uint32(hdr[4:8]))
		if _, err := io.ReadFull(s.stream, payload); err != nil {
			s.end(err)
			return &types.ContainerLogsResponse{StreamEnded: true, EndReason: s.reason}, io.EOF
		}
	}

	timestamp := time.Now()
	message := string(payload)
	if s.timestamps {
		parts := strings.SplitN(message, " ", 2)
		if len(parts) == 2 {
			if t, err := time.Parse(time.RFC3339Nano, parts[0]); err == nil {
				timestamp = t
				message = parts[1]
			}
		}
	}

	isTail := s.tailLeft > 0
	if isTail {
		s.tailLeft--
	}

	return &types.ContainerLogsResponse{
		Entry: &types.ContainerLogEntry{
			Timestamp: timestamp,
			Message:   strings.TrimSuffix(message, "\n"),
			IsStdout:  streamType == 1,
			IsStderr:  streamType == 2,
		},
		IsTail: isTail,
	}, nil
}

// end records why the stream stopped. Our own cancel and a clean EOF are silent.
func (s *localDockerLogStream) end(err error) {
	s.ended = true
	if s.ctx.Err() == nil && err != nil && err != io.EOF {
		s.reason = err.Error()
	}
}

func (s *localDockerLogStream) Context() context.Context {
	return s.ctx
}

func (s *localDockerLogStream) CloseSend() error {
	s.cancel()
	return s.stream.Close()
}

// GetContainerStats implements types.DockerClient
func (c *LocalClient) GetContainerStats(ctx context.Context, req *types.ContainerStatsRequest) (types.DockerStatsStream, error) {
	ctx, cancel := context.WithCancel(ctx)
	reader, err := c.cli.ContainerStats(ctx, req.ContainerID, req.Stream)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("container stats: %w", err)
	}

	return &localDockerStatsStream{
		body:   reader.Body,
		dec:    json.NewDecoder(reader.Body),
		cancel: cancel,
		ctx:    ctx,
		id:     req.ContainerID,
	}, nil
}

type localDockerStatsStream struct {
	body   io.ReadCloser
	dec    *json.Decoder
	cancel context.CancelFunc
	ctx    context.Context
	id     string
	ended  bool
}

func (s *localDockerStatsStream) Recv() (*types.ContainerStatsResponse, error) {
	if s.ended {
		return &types.ContainerStatsResponse{StreamEnded: true}, io.EOF
	}

	var stats container.Stats
	if err := s.dec.Decode(&stats); err != nil {
		s.ended = true
		return &types.ContainerStatsResponse{StreamEnded: true}, io.EOF
	}

	return &types.ContainerStatsResponse{Stats: statsToType(stats, s.id)}, nil
}

func statsToType(s container.Stats, id string) *types.ContainerStats {
	cpuTotal := s.CPUStats.CPUUsage.TotalUsage
	cpuSystem := s.CPUStats.SystemUsage
	cpuOnline := uint64(s.CPUStats.OnlineCPUs)
	if cpuOnline == 0 {
		cpuOnline = uint64(len(s.CPUStats.CPUUsage.PercpuUsage))
	}
	// Podman may report neither; the host CPU count keeps percentages sane.
	if cpuOnline == 0 {
		cpuOnline = uint64(runtime.NumCPU())
	}

	var netRx, netTx uint64
	for _, n := range s.Networks {
		netRx += n.RxBytes
		netTx += n.TxBytes
	}

	var blkRead, blkWrite uint64
	for _, b := range s.BlkioStats.IoServiceBytesRecursive {
		switch {
		case strings.EqualFold(b.Op, "read"):
			blkRead += b.Value
		case strings.EqualFold(b.Op, "write"):
			blkWrite += b.Value
		}
	}

	when := s.Read
	if when.IsZero() {
		when = time.Now()
	}
	if s.ID != "" {
		id = s.ID
	}

	return &types.ContainerStats{
		ContainerID:     shortID(id),
		Timestamp:       when,
		CPUTotalUsage:   cpuTotal,
		CPUSystemUsage:  cpuSystem,
		CPUOnlineCPUs:   cpuOnline,
		MemoryUsage:     s.MemoryStats.Usage,
		MemoryLimit:     s.MemoryStats.Limit,
		MemoryMaxUsage:  s.MemoryStats.MaxUsage,
		NetworkRxBytes:  netRx,
		NetworkTxBytes:  netTx,
		BlockReadBytes:  blkRead,
		BlockWriteBytes: blkWrite,
		PIDsCurrent:     s.PidsStats.Current,
	}
}

func (s *localDockerStatsStream) Context() context.Context {
	return s.ctx
}

func (s *localDockerStatsStream) CloseSend() error {
	s.cancel()
	return s.body.Close()
}

// ControlContainer implements types.DockerClient
func (c *LocalClient) ControlContainer(ctx context.Context, req *types.ControlContainerRequest) (*types.ControlContainerResponse, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	var err error
	switch req.Action {
	case types.ContainerControlStart:
		err = c.cli.ContainerStart(ctx, req.ContainerID, container.StartOptions{})
	case types.ContainerControlStop:
		timeout := int(req.Timeout)
		err = c.cli.ContainerStop(ctx, req.ContainerID, container.StopOptions{Timeout: &timeout})
	case types.ContainerControlRestart:
		timeout := int(req.Timeout)
		err = c.cli.ContainerRestart(ctx, req.ContainerID, container.StopOptions{Timeout: &timeout})
	case types.ContainerControlPause:
		err = c.cli.ContainerPause(ctx, req.ContainerID)
	case types.ContainerControlUnpause:
		err = c.cli.ContainerUnpause(ctx, req.ContainerID)
	case types.ContainerControlKill:
		signal := req.Signal
		if signal == 0 {
			signal = 9 // SIGKILL
		}
		err = c.cli.ContainerKill(ctx, req.ContainerID, strconv.Itoa(int(signal)))
	case types.ContainerControlRemove:
		err = c.cli.ContainerRemove(ctx, req.ContainerID, container.RemoveOptions{Force: true})
	default:
		return &types.ControlContainerResponse{
			Success:  false,
			Message:  "unknown action",
			ExitCode: 1,
		}, nil
	}

	if err != nil {
		return &types.ControlContainerResponse{
			Success:  false,
			Message:  err.Error(),
			ExitCode: 1,
		}, nil
	}

	return &types.ControlContainerResponse{
		Success:  true,
		Message:  "ok",
		ExitCode: 0,
	}, nil
}

func (c *LocalClient) Close() error {
	return c.cli.Close()
}
