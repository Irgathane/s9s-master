package main

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// Every row must be exactly the terminal width: wider wraps and pushes the
// footer off screen, narrower leaves the cursor bar ragged.
func TestRowsFitAnyWidth(t *testing.T) {
	for width := 6; width <= 200; width++ {
		m := testModel(t, width)
		vis := m.visible()
		widths := m.columnWidths(vis)
		for i := range vis {
			if got := lipgloss.Width(m.serviceLine(vis, widths, i)); got != width {
				t.Fatalf("width %d: row %d is %d cells, want %d", width, i, got, width)
			}
		}
		if got := lipgloss.Width(m.renderHeader()); got != width {
			t.Fatalf("width %d: header is %d cells", width, got)
		}
		if got := lipgloss.Width(m.renderFooter()); got != width {
			t.Fatalf("width %d: footer is %d cells", width, got)
		}
	}
}

func TestLayoutFillsHeight(t *testing.T) {
	for height := 3; height <= 40; height++ {
		m := testModel(t, 100)
		m.height = height
		if got := lipgloss.Height(m.layout()); got != height {
			t.Fatalf("height %d: layout is %d rows", height, got)
		}
	}
}

const sampleUnitFile = `# /usr/lib/systemd/system/demo.service
[Unit]
Description=Demo
After=network.target

[Service]
ExecStart=/usr/bin/demo --with-a-long-argument-that-must-wrap --another-one
Type=simple

[Install]
WantedBy=multi-user.target
`

func unitModel(t *testing.T, width, height int) Model {
	t.Helper()
	m := testModel(t, width)
	m.height = height
	m.showUnit = true
	m.pane = unitPane{
		name: "demo.service",
		info: unitInfo{
			Description:  "Demo",
			LoadState:    "loaded",
			ActiveState:  "active",
			SubState:     "running",
			MainPID:      "1234",
			FragmentPath: "/usr/lib/systemd/system/demo.service",
			File:         sampleUnitFile,
		},
	}
	return m
}

func TestUnitViewFitsAnyWidth(t *testing.T) {
	for width := 6; width <= 200; width++ {
		m := unitModel(t, width, 30)
		for _, line := range strings.Split(m.renderUnit(), "\n") {
			if got := lipgloss.Width(line); got != 0 && got != width {
				t.Fatalf("width %d: unit line is %d cells: %q", width, got, line)
			}
		}
		if got := lipgloss.Width(m.renderHeader()); got != width {
			t.Fatalf("width %d: unit header is %d cells", width, got)
		}
		if got := lipgloss.Width(m.renderFooter()); got != width {
			t.Fatalf("width %d: unit footer is %d cells", width, got)
		}
	}
}

func TestUnitViewFillsHeight(t *testing.T) {
	for height := 3; height <= 40; height++ {
		m := unitModel(t, 100, height)
		if got := lipgloss.Height(m.layout()); got != height {
			t.Fatalf("height %d: layout is %d rows", height, got)
		}
	}
}

func TestUnitErrorReplacesTheBody(t *testing.T) {
	m := unitModel(t, 80, 20)
	m.pane.err = errors.New("systemctl not found — is systemd running on this machine?")

	body := m.renderUnit()
	if strings.Contains(body, "FragmentPath") {
		t.Error("an error still drew the properties block")
	}
	if got := lipgloss.Width(body); got != 80 {
		t.Errorf("error body is %d cells, want 80", got)
	}
}

func TestWrapText(t *testing.T) {
	lines := wrapText(sampleUnitFile, 24)
	for _, line := range lines {
		if got := lipgloss.Width(line); got > 24 {
			t.Fatalf("wrapped line is %d cells: %q", got, line)
		}
	}
	if len(lines) <= strings.Count(sampleUnitFile, "\n") {
		t.Errorf("long lines were not wrapped: %d lines", len(lines))
	}
	if got := wrapText("", 20); len(got) != 0 {
		t.Errorf("wrapText(\"\") = %q, want nothing", got)
	}
}

func TestNarrowTerminalKeepsQuitHint(t *testing.T) {
	m := testModel(t, 24)
	if footer := m.renderFooter(); !containsText(footer, "quit") {
		t.Errorf("24-column footer lost the quit hint: %q", footer)
	}
}

func TestNarrowUnitViewKeepsBackHint(t *testing.T) {
	m := unitModel(t, 24, 20)
	if footer := m.renderFooter(); !containsText(footer, "back") {
		t.Errorf("24-column unit footer lost the back hint: %q", footer)
	}
}

func TestPad(t *testing.T) {
	cases := []struct {
		in   string
		w    int
		want string
	}{
		{"abc", 5, "abc  "},
		{"abcdef", 3, "ab…"},
		{"abc", 0, ""},
		{"héllo", 4, "hél…"},
		{"", 2, "  "},
	}
	for _, c := range cases {
		if got := pad(c.in, c.w); got != c.want {
			t.Errorf("pad(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
	}
}

// containsText ignores ANSI colour codes when looking for plain text.
func containsText(styled, want string) bool {
	return strings.Contains(stripANSI(styled), want)
}

func stripANSI(s string) string {
	return ansiCode.ReplaceAllString(s, "")
}

var ansiCode = regexp.MustCompile("\x1b\\[[0-9;]*m")
