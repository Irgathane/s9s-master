package types

import (
	"context"
	"strconv"
	"time"
)

// ============================================================
// Host Reference
// ============================================================

type HostRef struct {
	Name       string
	Address    string // IP or hostname
	AgentPort  uint32
	SSHUser    string
	SSHKeyPath string
	Token      string // Ed25519 private key (base64)
}

func (h HostRef) GRPCAddress() string {
	if h.AgentPort == 0 {
		return h.Address + ":5999"
	}
	return h.Address + ":" + strconv.FormatUint(uint64(h.AgentPort), 10)
}

// Stream interfaces shared by the gRPC client and the local clients.

type SystemdLogStream interface {
	Recv() (*StreamLogsResponse, error)
	Context() context.Context
	CloseSend() error
}

type DockerLogStream interface {
	Recv() (*ContainerLogsResponse, error)
	Context() context.Context
	CloseSend() error
}

type DockerStatsStream interface {
	Recv() (*ContainerStatsResponse, error)
	Context() context.Context
	CloseSend() error
}

// ============================================================
// Systemd Types
// ============================================================

type UnitLoadState int

const (
	LoadStateUnspecified UnitLoadState = iota
	LoadStateLoaded
	LoadStateNotFound
	LoadStateBadSetting
	LoadStateError
	LoadStateMasked
)

type UnitActiveState int

const (
	ActiveStateUnspecified UnitActiveState = iota
	ActiveStateActive
	ActiveStateReloading
	ActiveStateInactive
	ActiveStateFailed
	ActiveStateActivating
	ActiveStateDeactivating
	ActiveStateMaintenance
)

type UnitSubState int

const (
	SubStateUnspecified UnitSubState = iota
	SubStateRunning
	SubStateExited
	SubStateDead
	SubStateFailed
	SubStateAutoRestart
	SubStateInactive
	SubStateActivating
	SubStateDeactivating
	SubStatePreStart
	SubStateStartPre
	SubStateStart
	SubStateStartPost
	SubStateStop
	SubStateStopPost
	SubStateReload
	SubStateReloadPost
)

type Unit struct {
	Name         string
	Description  string
	LoadState    UnitLoadState
	ActiveState  UnitActiveState
	SubState     UnitSubState
	MainPID      uint32
	FragmentPath string
	Properties   map[string]string
	Host         HostRef
}

func (u *Unit) IsRunning() bool {
	return u.ActiveState == ActiveStateActive && u.SubState == SubStateRunning
}

func (u *Unit) IsFailed() bool {
	return u.ActiveState == ActiveStateFailed || u.SubState == SubStateFailed
}

func (u *Unit) ColorKey() string {
	switch u.ActiveState {
	case ActiveStateActive:
		if u.SubState == SubStateRunning {
			return "running"
		}
		return "active"
	case ActiveStateFailed:
		return "failed"
	case ActiveStateActivating, ActiveStateReloading:
		return "activating"
	default:
		return "inactive"
	}
}

type ListUnitsRequest struct {
	Host   HostRef
	All    bool
	Types  []string
	States []string
}

type ListUnitsResponse struct {
	Units []Unit
}

type GetUnitRequest struct {
	Host HostRef
	Name string
}

type GetUnitResponse struct {
	Unit            Unit
	UnitFileContent string
}

type UnitControlAction int

const (
	UnitControlUnspecified UnitControlAction = iota
	UnitControlStart
	UnitControlStop
	UnitControlRestart
	UnitControlReload
	UnitControlEnable
	UnitControlDisable
	UnitControlMask
	UnitControlUnmask
)

type ControlUnitRequest struct {
	Host    HostRef
	Name    string
	Action  UnitControlAction
	Confirm bool
}

type ControlUnitResponse struct {
	Success  bool
	Message  string
	ExitCode int32
}

type LogEntry struct {
	Timestamp        time.Time
	Message          string
	Priority         int32 // 0-7
	UnitName         string
	SyslogIdentifier string
	Fields           map[string]string
}

func (l *LogEntry) TimeString() string {
	return l.Timestamp.Format("15:04:05")
}

func (l *LogEntry) PriorityColor() string {
	switch {
	case l.Priority <= 3: // emerg, alert, crit, err
		return "error"
	case l.Priority == 4: // warning
		return "warning"
	case l.Priority == 7: // debug
		return "debug"
	default: // notice, info
		return "default"
	}
}

type StreamLogsRequest struct {
	Host       HostRef
	UnitName   string
	TailLines  int32
	Follow     bool
	TimeRange  *TimeRange
	Priorities []int32
}

type StreamLogsResponse struct {
	Entry       *LogEntry
	IsTail      bool
	StreamEnded bool
	EndReason   string
}

type TimeRange struct {
	Start time.Time
	End   time.Time
}

// ============================================================
// Docker Types
// ============================================================

type ContainerState int

const (
	ContainerStateUnspecified ContainerState = iota
	ContainerStateCreated
	ContainerStateRunning
	ContainerStatePaused
	ContainerStateRestarting
	ContainerStateExited
	ContainerStateDead
	ContainerStateRemoving
)

type Container struct {
	ID         string
	Name       string
	Image      string
	ImageID    string
	State      ContainerState
	Status     string
	Labels     map[string]string
	Ports      map[string]string
	CreatedAt  time.Time
	StartedAt  time.Time
	FinishedAt time.Time
	Host       HostRef
}

func (c *Container) IsRunning() bool {
	return c.State == ContainerStateRunning
}

type ListContainersRequest struct {
	Host    HostRef
	All     bool
	Filters map[string]string
}

type ListContainersResponse struct {
	Containers []Container
}

type GetContainerRequest struct {
	Host     HostRef
	IDOrName string
}

type GetContainerResponse struct {
	Container  Container
	ConfigJSON string
}

type ContainerLogsRequest struct {
	Host        HostRef
	ContainerID string
	TailLines   int32
	Follow      bool
	Timestamps  bool
	TimeRange   *TimeRange
	Stdout      bool
	Stderr      bool
}

type ContainerLogEntry struct {
	Timestamp time.Time
	Message   string
	IsStdout  bool
	IsStderr  bool
}

type ContainerLogsResponse struct {
	Entry       *ContainerLogEntry
	IsTail      bool
	StreamEnded bool
	EndReason   string
}

type ContainerStatsRequest struct {
	Host        HostRef
	ContainerID string
	Stream      bool
}

type ContainerStats struct {
	ContainerID     string
	Timestamp       time.Time
	CPUTotalUsage   uint64
	CPUSystemUsage  uint64
	CPUOnlineCPUs   uint64
	MemoryUsage     uint64
	MemoryLimit     uint64
	MemoryMaxUsage  uint64
	NetworkRxBytes  uint64
	NetworkTxBytes  uint64
	BlockReadBytes  uint64
	BlockWriteBytes uint64
	PIDsCurrent     uint64
}

func (s *ContainerStats) CPUPercent() float64 {
	if s.CPUSystemUsage == 0 || s.CPUOnlineCPUs == 0 {
		return 0
	}
	return float64(s.CPUTotalUsage) / float64(s.CPUSystemUsage) * float64(s.CPUOnlineCPUs) * 100
}

func (s *ContainerStats) MemoryPercent() float64 {
	if s.MemoryLimit == 0 {
		return 0
	}
	return float64(s.MemoryUsage) / float64(s.MemoryLimit) * 100
}

type ContainerStatsResponse struct {
	Stats       *ContainerStats
	StreamEnded bool
}

type ContainerControlAction int

const (
	ContainerControlUnspecified ContainerControlAction = iota
	ContainerControlStart
	ContainerControlStop
	ContainerControlRestart
	ContainerControlPause
	ContainerControlUnpause
	ContainerControlKill
	ContainerControlRemove
)

type ControlContainerRequest struct {
	Host        HostRef
	ContainerID string
	Action      ContainerControlAction
	Signal      int32
	Timeout     int32
	Confirm     bool
}

type ControlContainerResponse struct {
	Success  bool
	Message  string
	ExitCode int32
}

// ============================================================
// Host/Health Types
// ============================================================

type HostInfo struct {
	Host           HostRef
	Hostname       string
	OS             string
	Kernel         string
	Arch           string
	UptimeSeconds  int64
	AgentConnected bool
	AgentVersion   string
	// Host resource stats (whole numbers)
	CPUPercent       int64 // total CPU usage % (0-100)
	MemoryPercent    int64 // total RAM usage % (0-100)
	DiskTotalBytes   int64 // total disk space for /
	DiskUsedBytes    int64 // used disk space for /
	DiskFreeBytes    int64 // free disk space for /
	NetRxBytesPerSec int64 // network RX bytes/sec
	NetTxBytesPerSec int64 // network TX bytes/sec
	DockerAvailable  bool  // whether Docker/Podman is available on this host
}

type HealthCheckRequest struct {
	Host HostRef
}

type HealthCheckResponse struct {
	Healthy bool
	Message string
	Info    HostInfo
}
