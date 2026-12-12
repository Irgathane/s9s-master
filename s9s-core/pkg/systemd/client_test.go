package systemd

import (
	"bufio"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/eneso/s9s-core/pkg/types"
)

func TestParseJournalEntryRealFixture(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "journal.json"))
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer f.Close()

	decoded := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		entry, ok := parseJournalEntry(scanner.Bytes())
		if !ok {
			continue
		}
		decoded++
		if entry.Message == "" {
			t.Error("decoded entry has empty message")
		}
		if entry.Priority < 0 || entry.Priority > 7 {
			t.Errorf("priority out of range: %d", entry.Priority)
		}
		if entry.Timestamp.IsZero() {
			t.Error("real fixture entry has zero timestamp")
		}
	}
	if decoded == 0 {
		t.Fatal("no entries decoded from real journalctl fixture")
	}
}

func TestParseJournalEntryTraps(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		ok      bool
		message string
	}{
		{"string message", `{"MESSAGE":"hello","PRIORITY":"6","__REALTIME_TIMESTAMP":"1700000000000000"}`, true, "hello"},
		{"byte array message", `{"MESSAGE":[104,105],"PRIORITY":"4","__REALTIME_TIMESTAMP":"1700000000000000"}`, true, "hi"},
		{"null message skipped", `{"MESSAGE":null,"PRIORITY":"6"}`, false, ""},
		{"missing message skipped", `{"PRIORITY":"6","_SYSTEMD_UNIT":"x.service"}`, false, ""},
		{"garbage skipped", `not json`, false, ""},
	}
	for _, c := range cases {
		entry, ok := parseJournalEntry([]byte(c.raw))
		if ok != c.ok {
			t.Errorf("%s: ok = %v, want %v", c.name, ok, c.ok)
			continue
		}
		if ok && entry.Message != c.message {
			t.Errorf("%s: message = %q, want %q", c.name, entry.Message, c.message)
		}
	}
}

func TestParseJournalEntryDefaults(t *testing.T) {
	entry, ok := parseJournalEntry([]byte(`{"MESSAGE":"x","PRIORITY":"bogus","__REALTIME_TIMESTAMP":"nope"}`))
	if !ok {
		t.Fatal("entry with bad priority/time must still decode")
	}
	if entry.Priority != 6 {
		t.Errorf("bad PRIORITY should default to 6, got %d", entry.Priority)
	}
	if !entry.Timestamp.IsZero() {
		t.Error("bad timestamp should stay zero, not fake a time")
	}

	entry, ok = parseJournalEntry([]byte(`{"MESSAGE":"x","PRIORITY":"99"}`))
	if !ok || entry.Priority != 6 {
		t.Errorf("out-of-range PRIORITY should default to 6, got %d", entry.Priority)
	}

	entry, ok = parseJournalEntry([]byte(`{"MESSAGE":"x","__REALTIME_TIMESTAMP":"1700000000123456","_SYSTEMD_UNIT":"cron.service","SYSLOG_IDENTIFIER":"CRON"}`))
	if !ok {
		t.Fatal("decode failed")
	}
	if got := entry.Timestamp.UnixMicro(); got != 1700000000123456 {
		t.Errorf("timestamp = %d µs, want 1700000000123456", got)
	}
	if entry.UnitName != "cron.service" || entry.SyslogIdentifier != "CRON" {
		t.Errorf("unit/syslog fields not decoded: %+v", entry)
	}
}

func TestStateParsers(t *testing.T) {
	if parseLoadState("loaded") != types.LoadStateLoaded ||
		parseLoadState("not-found") != types.LoadStateNotFound ||
		parseLoadState("masked") != types.LoadStateMasked ||
		parseLoadState("weird") != types.LoadStateUnspecified {
		t.Error("load state parsing wrong")
	}
	if parseActiveState("active") != types.ActiveStateActive ||
		parseActiveState("failed") != types.ActiveStateFailed ||
		parseActiveState("activating") != types.ActiveStateActivating ||
		parseActiveState("weird") != types.ActiveStateUnspecified {
		t.Error("active state parsing wrong")
	}
	if parseSubState("running") != types.SubStateRunning ||
		parseSubState("exited") != types.SubStateExited ||
		parseSubState("auto-restart") != types.SubStateAutoRestart ||
		parseSubState("weird") != types.SubStateUnspecified {
		t.Error("sub state parsing wrong")
	}
	if parsePID("") != 0 || parsePID("0") != 0 || parsePID("1234") != 1234 {
		t.Error("PID parsing wrong")
	}
}

// writeFakeJournalctl puts a fake journalctl first on PATH for one test.
func writeFakeJournalctl(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "journalctl")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestStreamLogsDecodesAndEnds(t *testing.T) {
	writeFakeJournalctl(t, `#!/bin/bash
printf '%s\n' '{"MESSAGE":"one","PRIORITY":"6","__REALTIME_TIMESTAMP":"1700000000000000"}'
printf '%s\n' '{"MESSAGE":[104,105],"PRIORITY":"4","__REALTIME_TIMESTAMP":"1700000001000000"}'
printf '%s\n' '{"MESSAGE":"three","PRIORITY":"3","__REALTIME_TIMESTAMP":"1700000002000000"}'
`)
	c := NewLocalClient(5 * time.Second)
	stream, err := c.StreamLogs(context.Background(), &types.StreamLogsRequest{
		UnitName: "x.service", TailLines: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.CloseSend()

	want := []struct {
		message string
		isTail  bool
	}{
		{"one", true}, {"hi", true}, {"three", false},
	}
	for i, w := range want {
		resp, err := stream.Recv()
		if err != nil {
			t.Fatalf("Recv %d: %v", i, err)
		}
		if resp.Entry == nil || resp.Entry.Message != w.message {
			t.Fatalf("Recv %d: got %+v, want message %q", i, resp, w.message)
		}
		if resp.IsTail != w.isTail {
			t.Errorf("Recv %d: IsTail = %v, want %v", i, resp.IsTail, w.isTail)
		}
	}

	resp, err := stream.Recv()
	if err != io.EOF || !resp.StreamEnded {
		t.Fatalf("expected StreamEnded + io.EOF, got resp=%+v err=%v", resp, err)
	}
	if resp.EndReason != "" {
		t.Errorf("clean exit should have no reason, got %q", resp.EndReason)
	}
}

func TestStreamLogsReportsStderrReason(t *testing.T) {
	writeFakeJournalctl(t, `#!/bin/bash
echo "Failed to add match: Permission denied" >&2
exit 1
`)
	c := NewLocalClient(5 * time.Second)
	stream, err := c.StreamLogs(context.Background(), &types.StreamLogsRequest{UnitName: "x.service"})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.CloseSend()

	resp, err := stream.Recv()
	if err != io.EOF || !resp.StreamEnded {
		t.Fatalf("expected StreamEnded + io.EOF, got resp=%+v err=%v", resp, err)
	}
	if !strings.Contains(resp.EndReason, "Permission denied") {
		t.Errorf("EndReason = %q, want stderr line", resp.EndReason)
	}
}

func TestStreamLogsCloseSendKillsProcess(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	writeFakeJournalctl(t, `#!/bin/bash
echo $$ > "`+pidFile+`"
printf '%s\n' '{"MESSAGE":"alive","PRIORITY":"6","__REALTIME_TIMESTAMP":"1700000000000000"}'
exec /bin/sleep 30
`)
	c := NewLocalClient(5 * time.Second)
	stream, err := c.StreamLogs(context.Background(), &types.StreamLogsRequest{
		UnitName: "x.service", Follow: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatal(err)
	}

	pidData, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidData)))
	if err != nil {
		t.Fatal(err)
	}

	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return // killed and reaped
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("journalctl pid %d still alive after CloseSend", pid)
}

func TestStreamLogsPriorityFilter(t *testing.T) {
	writeFakeJournalctl(t, `#!/bin/bash
printf '%s\n' '{"MESSAGE":"info","PRIORITY":"6","__REALTIME_TIMESTAMP":"1700000000000000"}'
printf '%s\n' '{"MESSAGE":"err","PRIORITY":"3","__REALTIME_TIMESTAMP":"1700000001000000"}'
`)
	c := NewLocalClient(5 * time.Second)
	stream, err := c.StreamLogs(context.Background(), &types.StreamLogsRequest{
		UnitName: "x.service", Priorities: []int32{3},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.CloseSend()

	resp, err := stream.Recv()
	if err != nil || resp.Entry.Message != "err" {
		t.Fatalf("priority filter let the wrong entry through: %+v err=%v", resp, err)
	}
	if _, err := stream.Recv(); err != io.EOF {
		t.Fatalf("expected EOF after filtered stream, got %v", err)
	}
}
