package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// logBufferMax caps the scrollback. Lines are dropped in blocks so the copy
// cost is amortised instead of paid on every single line.
const logBufferMax = 5000

// logLine is one journal entry, already decoded for display.
type logLine struct {
	when     time.Time
	hasTime  bool
	priority string
	message  string
}

// logStream is one running `journalctl -f` plus the goroutine feeding it.
// close() is the only way to end it, and it is safe to call twice.
type logStream struct {
	cmd     *exec.Cmd
	cancel  context.CancelFunc
	lines   chan logLine
	stop    chan struct{}
	stderr  *bytes.Buffer
	failure string // why journalctl stopped, when it stopped on its own
	once    sync.Once
}

func (s *logStream) close() {
	s.once.Do(func() {
		close(s.stop)
		s.cancel()
	})
}

type logsStartedMsg struct {
	unit   string
	stream *logStream
	err    error
}

type logLineMsg struct {
	stream *logStream
	line   logLine
}

type logEndedMsg struct {
	stream *logStream
	reason string
}

// startLogs launches journalctl for one unit. It runs inside a tea.Cmd, so the
// process starts and fails without ever blocking the UI.
func startLogs(unit string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())

		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "journalctl",
			"-u", unit, "-f", "-n", "200", "-o", "json", "--no-pager")
		cmd.Stderr = &stderr
		// If s9s dies without cleaning up, take journalctl down with it.
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}

		out, err := cmd.StdoutPipe()
		if err != nil {
			cancel()
			return logsStartedMsg{unit: unit, err: err}
		}
		if err := cmd.Start(); err != nil {
			cancel()
			return logsStartedMsg{unit: unit, err: execError(ctx, "journalctl", err, stderr.String())}
		}

		s := &logStream{
			cmd:    cmd,
			cancel: cancel,
			lines:  make(chan logLine, 1024),
			stop:   make(chan struct{}),
			stderr: &stderr,
		}
		go s.read(out)
		return logsStartedMsg{unit: unit, stream: s}
	}
}

// read decodes journal output until the process ends or the view lets go. It
// owns cmd.Wait, so the process is always reaped.
func (s *logStream) read(out io.ReadCloser) {
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	stopped := false
	for scanner.Scan() {
		line, ok := parseJournalJSON(scanner.Bytes())
		if !ok {
			continue
		}
		select {
		case s.lines <- line:
		case <-s.stop:
			stopped = true
		}
		if stopped {
			break
		}
	}

	_ = s.cmd.Wait() // reap it before announcing the end
	if !stopped {
		// Only our own kill is uninteresting; a stream that died by itself has
		// something to say, usually on stderr.
		s.failure = firstLine(s.stderr.String())
	}
	close(s.lines)
}

// waitForLogs hands one line to Update, which re-arms it for the next. A closed
// channel means the stream is over.
func waitForLogs(s *logStream) tea.Cmd {
	return func() tea.Msg {
		line, ok := <-s.lines
		if !ok {
			return logEndedMsg{stream: s, reason: s.failure}
		}
		return logLineMsg{stream: s, line: line}
	}
}

// parseJournalJSON decodes one journalctl -o json line. Entries without a
// message carry only journal metadata and are skipped.
func parseJournalJSON(raw []byte) (logLine, bool) {
	var entry struct {
		Message  json.RawMessage `json:"MESSAGE"`
		Priority string          `json:"PRIORITY"`
		Time     string          `json:"__REALTIME_TIMESTAMP"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return logLine{}, false
	}
	message, ok := decodeMessage(entry.Message)
	if !ok {
		return logLine{}, false
	}
	when, hasTime := parseJournalTime(entry.Time)
	return logLine{when: when, hasTime: hasTime, priority: entry.Priority, message: message}, true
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

// permissionHint explains a permission failure in the words the spec asks
// for: journald will not show logs to a user outside the journal group.
func permissionHint(reason string) string {
	low := strings.ToLower(reason)
	for _, phrase := range []string{"permission", "denied", "not seeing messages", "access"} {
		if strings.Contains(low, phrase) {
			return "add your user to the systemd-journal or adm group, or run s9s as root"
		}
	}
	return ""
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
