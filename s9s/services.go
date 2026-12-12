package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	refreshInterval = 2 * time.Second
	fetchTimeout    = 5 * time.Second
)

// service is one row of the service list.
type service struct {
	Unit        string `json:"unit"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
}

// servicesMsg carries the result of one systemctl call back to Update.
type servicesMsg struct {
	services []service
	err      error
}

type refreshTickMsg struct{}

// refreshTick schedules the next automatic refresh.
func refreshTick() tea.Cmd {
	return tea.Tick(refreshInterval, func(time.Time) tea.Msg {
		return refreshTickMsg{}
	})
}

// fetchServices asks systemd for every service unit. It runs in its own
// goroutine (inside a tea.Cmd), so it can never block the UI.
func fetchServices() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()

		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "systemctl",
			"list-units", "--type=service", "--all", "--output=json")
		cmd.Stderr = &stderr

		out, err := cmd.Output()
		if err != nil {
			return servicesMsg{err: execError(ctx, "systemctl", err, stderr.String())}
		}

		var list []service
		if err := json.Unmarshal(out, &list); err != nil {
			return servicesMsg{err: errors.New("cannot read systemctl output: " + err.Error())}
		}
		return servicesMsg{services: list}
	}
}

// execError turns a failed command into one readable line for the UI.
func execError(ctx context.Context, command string, err error, stderr string) error {
	if ctx.Err() == context.DeadlineExceeded {
		return errors.New(command + " did not answer within 5s")
	}
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New(command + " not found — is systemd running on this machine?")
	}
	if line := firstLine(stderr); line != "" {
		return errors.New(line)
	}
	return err
}

// unitInfo is everything the unit file view shows for one unit.
type unitInfo struct {
	Description  string
	LoadState    string
	ActiveState  string
	SubState     string
	MainPID      string
	FragmentPath string
	File         string
	FileErr      error // systemctl cat failed, e.g. no unit file exists
}

// unitMsg carries one unit's details back to Update.
type unitMsg struct {
	name string
	info unitInfo
	err  error
}

// fetchUnit reads `systemctl show` and `systemctl cat` off the UI goroutine.
// A missing unit file is not an error: the properties still describe a
// not-found unit, and FileErr explains why there is no file to show.
func fetchUnit(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()

		var showErr bytes.Buffer
		show := exec.CommandContext(ctx, "systemctl", "show", name)
		show.Stderr = &showErr
		showOut, err := show.Output()
		if err != nil {
			return unitMsg{name: name, err: execError(ctx, "systemctl", err, showErr.String())}
		}

		info := parseShow(string(showOut))

		var catErr bytes.Buffer
		cat := exec.CommandContext(ctx, "systemctl", "cat", name)
		cat.Stderr = &catErr
		catOut, err := cat.Output()
		if err != nil {
			info.FileErr = errors.New(firstLine(catErr.String()))
			if info.FileErr.Error() == "" {
				info.FileErr = err
			}
		} else {
			info.File = string(catOut)
		}
		return unitMsg{name: name, info: info}
	}
}

// parseShow keeps the properties the view shows and ignores the rest of
// systemctl's hundred-odd lines.
func parseShow(out string) unitInfo {
	var info unitInfo
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "Description":
			info.Description = value
		case "LoadState":
			info.LoadState = value
		case "ActiveState":
			info.ActiveState = value
		case "SubState":
			info.SubState = value
		case "MainPID":
			info.MainPID = value
		case "FragmentPath":
			info.FragmentPath = value
		}
	}
	return info
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
