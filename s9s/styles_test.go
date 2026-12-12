package main

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestStateColours(t *testing.T) {
	cases := []struct {
		state string
		want  lipgloss.TerminalColor
	}{
		{"active", okColour},
		{"running", okColour}, // the spec names "running"; systemd calls it active
		{"failed", failColour},
		{"activating", warnColour},
		{"inactive", inactiveColour},
		{"reloading", bodyColour},
	}
	for _, c := range cases {
		if got := stateColour(c.state); got != c.want {
			t.Errorf("stateColour(%q) = %v, want %v", c.state, got, c.want)
		}
	}
}
