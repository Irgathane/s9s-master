package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	stringEntry = `{"MESSAGE":"hello","PRIORITY":"6","__REALTIME_TIMESTAMP":"1700000000000000"}`
	arrayEntry  = `{"MESSAGE":[104,105],"PRIORITY":"3","__REALTIME_TIMESTAMP":"1700000000000000"}`
)

func TestParseJournalStringMessage(t *testing.T) {
	line, ok := parseJournalJSON([]byte(stringEntry))
	if !ok {
		t.Fatal("string MESSAGE was rejected")
	}
	if line.message != "hello" {
		t.Errorf("message = %q, want hello", line.message)
	}
	if line.priority != "6" {
		t.Errorf("priority = %q, want 6", line.priority)
	}
	want := time.Unix(1700000000, 0)
	if !line.hasTime || !line.when.Equal(want) {
		t.Errorf("time = %v (hasTime %v), want %v", line.when, line.hasTime, want)
	}
}

func TestParseJournalByteArrayMessage(t *testing.T) {
	line, ok := parseJournalJSON([]byte(arrayEntry))
	if !ok {
		t.Fatal("array MESSAGE was rejected")
	}
	if line.message != "hi" {
		t.Errorf("message = %q, want hi", line.message)
	}
}

func TestParseJournalSkipsEntriesWithoutMessage(t *testing.T) {
	for _, raw := range []string{
		`{"PRIORITY":"6","__REALTIME_TIMESTAMP":"1700000000000000"}`,
		`{"MESSAGE":null}`,
		`not json at all`,
		`{"MESSAGE":17}`,
	} {
		if _, ok := parseJournalJSON([]byte(raw)); ok {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestParseJournalBadTimestampStillShowsTheMessage(t *testing.T) {
	line, ok := parseJournalJSON([]byte(`{"MESSAGE":"x","__REALTIME_TIMESTAMP":"soon"}`))
	if !ok || line.hasTime {
		t.Fatalf("ok=%v hasTime=%v, want message without a time", ok, line.hasTime)
	}
}

func TestPriorityColours(t *testing.T) {
	cases := map[string]lipgloss.TerminalColor{
		"0": failColour, "1": failColour, "2": failColour, "3": failColour,
		"4": warnColour, "5": bodyColour, "6": bodyColour, "7": inactiveColour,
		"": bodyColour,
	}
	for priority, want := range cases {
		if got := priorityColour(priority); got != want {
			t.Errorf("priorityColour(%q) = %v, want %v", priority, got, want)
		}
	}
}

func logModel(rows int) Model {
	m := newModel()
	m.loading, m.fetching = false, false
	m.width, m.height = 100, rows
	m.showLogs = true
	m.log = logPane{name: "demo.service", follow: true}
	return m
}

func TestLogBufferIsCapped(t *testing.T) {
	m := logModel(20)
	for i := 0; i < 6000; i++ {
		m.appendLog(logLine{message: "line"})
	}
	if len(m.log.lines) > logBufferMax {
		t.Errorf("buffer holds %d lines, want at most %d", len(m.log.lines), logBufferMax)
	}
	if len(m.log.lines) < logBufferMax-600 {
		t.Errorf("buffer dropped too much: %d lines", len(m.log.lines))
	}
}

func TestFollowShowsNewestLines(t *testing.T) {
	m := logModel(12)
	for i := 0; i < 100; i++ {
		m.appendLog(logLine{message: "line"})
	}
	rows := m.logRows()
	start, end := m.logWindow(rows)
	if end != 100 || end-start != rows {
		t.Errorf("window = [%d,%d) with %d rows, want the last %d", start, end, rows, rows)
	}
}

func TestScrollingPausesAndResumesFollow(t *testing.T) {
	m := logModel(12)
	for i := 0; i < 100; i++ {
		m.appendLog(logLine{message: "line"})
	}

	m.scrollLogs(-1)
	if m.log.follow {
		t.Error("scrolling up did not pause follow")
	}
	paused := m.log.scroll

	m.appendLog(logLine{message: "new"})
	if m.log.scroll != paused {
		t.Errorf("a new line moved a paused view: %d -> %d", paused, m.log.scroll)
	}

	m.scrollLogs(100) // page down past the bottom
	if !m.log.follow {
		t.Error("scrolling to the bottom did not resume follow")
	}
}

func TestTopPausesFollow(t *testing.T) {
	m := logModel(12)
	for i := 0; i < 100; i++ {
		m.appendLog(logLine{message: "line"})
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	got := updated.(Model)
	if got.log.follow || got.log.scroll != 0 {
		t.Errorf("g left follow=%v scroll=%d, want paused at 0", got.log.follow, got.log.scroll)
	}
}

func TestEscKillsTheStream(t *testing.T) {
	m := logModel(20)
	killed := false
	m.log.stream = &logStream{
		cancel: func() { killed = true },
		stop:   make(chan struct{}),
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	got := updated.(Model)

	if !killed {
		t.Error("esc did not cancel journalctl")
	}
	if got.showLogs || got.log.stream != nil {
		t.Error("esc left the log view open")
	}
}

func TestQuitKillsTheStream(t *testing.T) {
	m := logModel(20)
	killed := false
	m.log.stream = &logStream{
		cancel: func() { killed = true },
		stop:   make(chan struct{}),
	}

	m.quit()
	if !killed {
		t.Error("quitting left journalctl running")
	}
}

func TestClosingTwiceIsSafe(t *testing.T) {
	calls := 0
	s := &logStream{cancel: func() { calls++ }, stop: make(chan struct{})}
	s.close()
	s.close()
	if calls != 1 {
		t.Errorf("cancel called %d times, want 1", calls)
	}
}

func TestStaleLogMessagesAreIgnored(t *testing.T) {
	m := logModel(20)
	live := &logStream{cancel: func() {}, stop: make(chan struct{})}
	stale := &logStream{cancel: func() {}, stop: make(chan struct{})}
	m.log.stream = live

	updated, _ := m.Update(logLineMsg{stream: stale, line: logLine{message: "old"}})
	if got := updated.(Model); len(got.log.lines) != 0 {
		t.Errorf("a stale stream added %d lines", len(got.log.lines))
	}

	updated, _ = m.Update(logEndedMsg{stream: stale})
	if got := updated.(Model); got.log.ended {
		t.Error("a stale stream ended the live view")
	}
}

func TestPermissionHint(t *testing.T) {
	cases := map[string]bool{
		"Failed to add match: Permission denied": true,
		"Not seeing messages from other users":   true,
		"Access denied to the journal":           true,
		"No journal files were found":            false,
		"":                                       false,
	}
	for reason, want := range cases {
		if got := permissionHint(reason) != ""; got != want {
			t.Errorf("permissionHint(%q) gave a hint: %v, want %v", reason, got, want)
		}
	}
	if hint := permissionHint("permission denied"); !strings.Contains(hint, "systemd-journal") {
		t.Errorf("hint = %q, want it to name the group", hint)
	}
}

func TestLogBannersExplainAnEndedStream(t *testing.T) {
	m := logModel(20)
	m.log.ended = true

	banners := m.logBanners()
	if len(banners) != 1 || !containsText(banners[0], "press r to restart it") {
		t.Fatalf("banners = %q", banners)
	}

	m.log.reason = "Failed to add match: Permission denied"
	m.log.hint = permissionHint(m.log.reason)
	banners = m.logBanners()
	if len(banners) != 3 {
		t.Fatalf("got %d banner lines, want 3: %q", len(banners), banners)
	}
	if !containsText(banners[1], "Permission denied") {
		t.Errorf("reason line = %q", banners[1])
	}
	if !containsText(banners[2], "systemd-journal") {
		t.Errorf("hint line = %q", banners[2])
	}
}

func TestLogRowsAccountForBanners(t *testing.T) {
	m := logModel(20)
	if got := m.logRows(); got != 18 {
		t.Errorf("rows = %d, want 18", got)
	}
	m.log.ended = true
	if got := m.logRows(); got != 17 {
		t.Errorf("rows with the ended banner = %d, want 17", got)
	}
	m.log.reason, m.log.hint = "x", "y"
	if got := m.logRows(); got != 15 {
		t.Errorf("rows with three banners = %d, want 15", got)
	}
}

func TestLogViewFillsHeight(t *testing.T) {
	for height := 3; height <= 40; height++ {
		m := logModel(height)
		m.width = 100
		for i := 0; i < 5; i++ {
			m.appendLog(logLine{message: "a log line", priority: "6"})
		}
		m.log.ended = true
		m.log.reason = "a reason"
		m.log.hint = "a hint"
		if got := lipgloss.Height(m.layout()); got != height {
			t.Fatalf("height %d: log layout is %d rows", height, got)
		}
	}
}

func TestLogLineText(t *testing.T) {
	m := logModel(20)
	line := logLine{
		when:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local),
		hasTime:  true,
		priority: "6",
		message:  "first\nsecond\tthird",
	}
	text := m.logLineText(line)
	if !containsText(text, "03:04:05 first second third") {
		t.Errorf("log line text = %q", text)
	}
	if got := lipgloss.Width(text); got != m.width {
		t.Errorf("log line is %d cells wide, want %d", got, m.width)
	}
}

func TestLogLineWithoutTime(t *testing.T) {
	m := logModel(20)
	text := m.logLineText(logLine{message: "x"})
	if !strings.HasPrefix(stripANSI(text), "??:??:?? x") {
		t.Errorf("log line text = %q", stripANSI(text))
	}
}
