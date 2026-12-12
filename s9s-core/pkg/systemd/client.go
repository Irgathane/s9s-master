package systemd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/eneso/s9s-core/pkg/types"
)

// ============================================================
// Local Systemd Client (used by agent on VM)
// ============================================================

type LocalClient struct {
	timeout time.Duration
}

func NewLocalClient(timeout time.Duration) *LocalClient {
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	return &LocalClient{timeout: timeout}
}

func (c *LocalClient) run(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "systemctl", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("systemctl %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

func (c *LocalClient) runJSON(ctx context.Context, args ...string) (string, error) {
	return c.run(ctx, append([]string{"--output=json"}, args...)...)
}

// ListUnits implements types.SystemdClient
func (c *LocalClient) ListUnits(ctx context.Context, req *types.ListUnitsRequest) (*types.ListUnitsResponse, error) {
	args := []string{"list-units"}
	if req.All {
		args = append(args, "--all")
	}
	for _, t := range req.Types {
		args = append(args, "--type="+t)
	}
	for _, s := range req.States {
		args = append(args, "--state="+s)
	}

	out, err := c.runJSON(ctx, args...)
	if err != nil {
		return nil, err
	}

	var pbUnits []jsonUnit
	if err := json.Unmarshal([]byte(out), &pbUnits); err != nil {
		return nil, fmt.Errorf("parse units json: %w", err)
	}

	units := make([]types.Unit, 0, len(pbUnits))
	for _, u := range pbUnits {
		unit := types.Unit{
			Name:        u.Unit,
			Description: u.Description,
			LoadState:   parseLoadState(u.Load),
			ActiveState: parseActiveState(u.Active),
			SubState:    parseSubState(u.Sub),
			Host:        req.Host,
		}
		units = append(units, unit)
	}

	return &types.ListUnitsResponse{Units: units}, nil
}

// jsonUnit matches systemctl --output=json output
type jsonUnit struct {
	Unit        string `json:"unit"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
}

func parseLoadState(s string) types.UnitLoadState {
	switch s {
	case "loaded":
		return types.LoadStateLoaded
	case "not-found":
		return types.LoadStateNotFound
	case "bad-setting":
		return types.LoadStateBadSetting
	case "error":
		return types.LoadStateError
	case "masked":
		return types.LoadStateMasked
	default:
		return types.LoadStateUnspecified
	}
}

func parseActiveState(s string) types.UnitActiveState {
	switch s {
	case "active":
		return types.ActiveStateActive
	case "reloading":
		return types.ActiveStateReloading
	case "inactive":
		return types.ActiveStateInactive
	case "failed":
		return types.ActiveStateFailed
	case "activating":
		return types.ActiveStateActivating
	case "deactivating":
		return types.ActiveStateDeactivating
	case "maintenance":
		return types.ActiveStateMaintenance
	default:
		return types.ActiveStateUnspecified
	}
}

func parseSubState(s string) types.UnitSubState {
	switch s {
	case "running":
		return types.SubStateRunning
	case "exited":
		return types.SubStateExited
	case "dead":
		return types.SubStateDead
	case "failed":
		return types.SubStateFailed
	case "auto-restart":
		return types.SubStateAutoRestart
	case "inactive":
		return types.SubStateInactive
	case "activating":
		return types.SubStateActivating
	case "deactivating":
		return types.SubStateDeactivating
	default:
		return types.SubStateUnspecified
	}
}

// GetUnit implements types.SystemdClient
func (c *LocalClient) GetUnit(ctx context.Context, req *types.GetUnitRequest) (*types.GetUnitResponse, error) {
	// Get properties
	props, err := c.getProperties(ctx, req.Name)
	if err != nil {
		return nil, err
	}

	// Get unit file content
	content, err := c.catUnit(ctx, req.Name)
	if err != nil {
		// Not found is OK for some units
		content = ""
	}

	unit := types.Unit{
		Name:         req.Name,
		Description:  props["Description"],
		LoadState:    parseLoadState(props["LoadState"]),
		ActiveState:  parseActiveState(props["ActiveState"]),
		SubState:     parseSubState(props["SubState"]),
		MainPID:      parsePID(props["MainPID"]),
		FragmentPath: props["FragmentPath"],
		Properties:   props,
		Host:         req.Host,
	}

	return &types.GetUnitResponse{
		Unit:            unit,
		UnitFileContent: content,
	}, nil
}

func (c *LocalClient) getProperties(ctx context.Context, name string) (map[string]string, error) {
	out, err := c.run(ctx, "show", name, "--property=Description,LoadState,ActiveState,SubState,MainPID,FragmentPath")
	if err != nil {
		return nil, err
	}

	props := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			props[parts[0]] = parts[1]
		}
	}
	return props, nil
}

func (c *LocalClient) catUnit(ctx context.Context, name string) (string, error) {
	out, err := c.run(ctx, "cat", name)
	if err != nil {
		return "", err
	}
	return out, nil
}

func parsePID(s string) uint32 {
	if s == "" || s == "0" {
		return 0
	}
	pid, _ := strconv.ParseUint(s, 10, 32)
	return uint32(pid)
}

// ControlUnit implements types.SystemdClient
func (c *LocalClient) ControlUnit(ctx context.Context, req *types.ControlUnitRequest) (*types.ControlUnitResponse, error) {
	var action string
	switch req.Action {
	case types.UnitControlStart:
		action = "start"
	case types.UnitControlStop:
		action = "stop"
	case types.UnitControlRestart:
		action = "restart"
	case types.UnitControlReload:
		action = "reload"
	case types.UnitControlEnable:
		action = "enable"
	case types.UnitControlDisable:
		action = "disable"
	case types.UnitControlMask:
		action = "mask"
	case types.UnitControlUnmask:
		action = "unmask"
	default:
		return &types.ControlUnitResponse{
			Success:  false,
			Message:  "unknown action",
			ExitCode: 1,
		}, nil
	}

	out, err := c.run(ctx, action, req.Name)
	if err != nil {
		exitCode := 1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exitCode = ee.ExitCode()
		}
		return &types.ControlUnitResponse{
			Success:  false,
			Message:  err.Error(),
			ExitCode: int32(exitCode),
		}, nil
	}

	return &types.ControlUnitResponse{
		Success:  true,
		Message:  out,
		ExitCode: 0,
	}, nil
}

// StreamLogs implements types.SystemdClient
func (c *LocalClient) StreamLogs(ctx context.Context, req *types.StreamLogsRequest) (types.SystemdLogStream, error) {
	args := []string{"-u", req.UnitName, "-o", "json", "--no-pager"}

	if req.TailLines > 0 {
		args = append(args, "-n", strconv.Itoa(int(req.TailLines)))
	}
	if req.Follow {
		args = append(args, "-f")
	}
	if req.TimeRange != nil {
		if !req.TimeRange.Start.IsZero() {
			args = append(args, "--since", req.TimeRange.Start.Format("2006-01-02 15:04:05.000000"))
		}
		if !req.TimeRange.End.IsZero() {
			args = append(args, "--until", req.TimeRange.End.Format("2006-01-02 15:04:05.000000"))
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "journalctl", args...)
	cmd.Stderr = &stderr
	// If the parent dies without cleaning up, take journalctl down with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("journalctl -u %s: %w", req.UnitName, err)
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	// journalctl takes a single -p level or range, not a set; filter exactly here.
	var priorities map[int32]bool
	if len(req.Priorities) > 0 {
		priorities = make(map[int32]bool, len(req.Priorities))
		for _, p := range req.Priorities {
			priorities[p] = true
		}
	}

	return &localLogStream{
		cmd:        cmd,
		cancel:     cancel,
		scanner:    scanner,
		stderr:     &stderr,
		ctx:        ctx,
		tailLeft:   int(req.TailLines),
		priorities: priorities,
	}, nil
}

type localLogStream struct {
	cmd        *exec.Cmd
	cancel     context.CancelFunc
	scanner    *bufio.Scanner
	stderr     *bytes.Buffer
	ctx        context.Context
	tailLeft   int
	priorities map[int32]bool
	ended      bool
	reason     string
	waitOnce   sync.Once
}

func (s *localLogStream) Recv() (*types.StreamLogsResponse, error) {
	if s.ended {
		return &types.StreamLogsResponse{StreamEnded: true, EndReason: s.reason}, io.EOF
	}

	for s.scanner.Scan() {
		entry, ok := parseJournalEntry(s.scanner.Bytes())
		if !ok {
			continue
		}
		if s.priorities != nil && !s.priorities[entry.Priority] {
			continue
		}
		isTail := s.tailLeft > 0
		if isTail {
			s.tailLeft--
		}
		return &types.StreamLogsResponse{Entry: entry, IsTail: isTail}, nil
	}

	s.wait()
	s.ended = true
	// Our own cancel is uninteresting; a stream that died on its own usually
	// says why on stderr.
	if s.ctx.Err() == nil {
		s.reason = firstLine(s.stderr.String())
	}
	return &types.StreamLogsResponse{StreamEnded: true, EndReason: s.reason}, io.EOF
}

func (s *localLogStream) Context() context.Context {
	return s.ctx
}

func (s *localLogStream) CloseSend() error {
	s.cancel()
	s.wait()
	return nil
}

// wait reaps the process exactly once, whether Recv or CloseSend gets there first.
func (s *localLogStream) wait() {
	s.waitOnce.Do(func() { _ = s.cmd.Wait() })
}

// parseJournalEntry decodes one journalctl -o json line. Entries without a
// usable message carry only journal metadata and are skipped.
func parseJournalEntry(raw []byte) (*types.LogEntry, bool) {
	var entry struct {
		Message  json.RawMessage `json:"MESSAGE"`
		Priority string          `json:"PRIORITY"`
		Time     string          `json:"__REALTIME_TIMESTAMP"`
		Unit     string          `json:"_SYSTEMD_UNIT"`
		SyslogID string          `json:"SYSLOG_IDENTIFIER"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, false
	}
	message, ok := decodeMessage(entry.Message)
	if !ok {
		return nil, false
	}
	when, _ := parseJournalTime(entry.Time)
	priority, err := strconv.Atoi(entry.Priority)
	if err != nil || priority < 0 || priority > 7 {
		priority = 6 // journald's default when PRIORITY is absent
	}
	return &types.LogEntry{
		Timestamp:        when,
		Message:          message,
		Priority:         int32(priority),
		UnitName:         entry.Unit,
		SyslogIdentifier: entry.SyslogID,
	}, true
}

// decodeMessage handles MESSAGE being a JSON string or an array of byte values;
// journald produces both.
func decodeMessage(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", false
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", false
		}
		return s, true
	}
	var b []byte
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", false
	}
	return string(b), true
}

// parseJournalTime turns the string of microseconds since the epoch into a
// time. The string form is what journalctl emits, and it does not fit an int.
func parseJournalTime(s string) (time.Time, bool) {
	micros, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(0, micros*int64(time.Microsecond)), true
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func (c *LocalClient) Close() error {
	return nil
}
