package main

import (
	"context"
	"flag"
	"fmt"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/eneso/s9s-core/pkg/types"
)

type appState int

const (
	stateUnits appState = iota
	stateContainers
)

type hostStats struct {
	CPUPercent    int64
	MemoryPercent int64
	DiskTotal     int64
	DiskUsed      int64
	DiskFree      int64
	NetRxBytesSec int64
	NetTxBytesSec int64
}

func main() {
	configPath := flag.String("config", DefaultConfigPath(), "hosts.toml path")
	flag.Parse()

	a := app.New()
	w := a.NewWindow("s9s")
	w.Resize(fyne.NewSize(1200, 720))

	hostsSvc := NewHostsService(*configPath)
	unitsSvc := NewUnitsService(nil)
	containersSvc := NewContainersService(nil)

	// Shared state
	var currentState appState = stateUnits
	var selectedHost string
	var currentHostStats hostStats

	// Views
	hostsView := newHostsView(w, hostsSvc)

	var unitsView *unitsView
	var containersView *containersView
	var logsView *logsView
	var containerLogsView *containerLogsView

	var rebuildContent func()

	hostsView.onHostSelect = func(name string) {
		selectedHost = name
		currentState = stateUnits
		rebuildContent()
	}

	// Host stats label at top
	statsLabel := widget.NewLabel("Select a host")
	statsLabel.Alignment = fyne.TextAlignLeading
	statsLabel.TextStyle = fyne.TextStyle{Monospace: true}

	// Host stats refresh ticker
	var statsTicker *time.Ticker
	var statsCancel context.CancelFunc
	var statsMu sync.Mutex

	var fetchAndUpdateStats func(ctx context.Context)

	startStatsRefresh := func() {
		statsMu.Lock()
		if statsTicker != nil {
			statsTicker.Stop()
		}
		if statsCancel != nil {
			statsCancel()
		}
		statsMu.Unlock()

		ctx, cancel := context.WithCancel(context.Background())
		statsCancel = cancel

		// Initial fetch
		fetchAndUpdateStats(ctx)

		statsTicker = time.NewTicker(3 * time.Second)
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-statsTicker.C:
					fetchAndUpdateStats(ctx)
				}
			}
		}()
	}

	stopStatsRefresh := func() {
		statsMu.Lock()
		if statsTicker != nil {
			statsTicker.Stop()
			statsTicker = nil
		}
		if statsCancel != nil {
			statsCancel()
			statsCancel = nil
		}
		statsMu.Unlock()
	}

	fetchAndUpdateStats = func(ctx context.Context) {
		if selectedHost == "" {
			return
		}
		client, err := hostsSvc.ClientForHost(selectedHost)
		if err != nil || client == nil {
			return
		}
		resp, err := client.HealthCheck(ctx, &types.HealthCheckRequest{})
		if err != nil || resp.Info.Hostname == "" {
			return
		}
		info := resp.Info
		statsMu.Lock()
		currentHostStats = hostStats{
			CPUPercent:    info.CPUPercent,
			MemoryPercent: info.MemoryPercent,
			DiskTotal:     info.DiskTotalBytes,
			DiskUsed:      info.DiskUsedBytes,
			DiskFree:      info.DiskFreeBytes,
			NetRxBytesSec: info.NetRxBytesPerSec,
			NetTxBytesSec: info.NetTxBytesPerSec,
		}
		statsMu.Unlock()

		fyne.Do(func() {
			diskUsedGB := float64(currentHostStats.DiskUsed) / (1024 * 1024 * 1024)
			diskTotalGB := float64(currentHostStats.DiskTotal) / (1024 * 1024 * 1024)
			netRxMB := float64(currentHostStats.NetRxBytesSec) / (1024 * 1024)
			netTxMB := float64(currentHostStats.NetTxBytesSec) / (1024 * 1024)
			statsLabel.SetText(fmt.Sprintf("CPU %%%d  RAM %%%d  Disk %.1f/%.1f GB  Net %.1f/%.1f MB/s",
				currentHostStats.CPUPercent,
				currentHostStats.MemoryPercent,
				diskUsedGB, diskTotalGB,
				netRxMB, netTxMB))
		})
	}

	rebuildContent = func() {
		stopStatsRefresh()

		if selectedHost == "" {
			w.SetContent(container.NewBorder(
				statsLabel,
				nil, nil, nil,
				hostsView.content(),
			))
			return
		}

		hostRef := hostsSvc.HostRef(selectedHost)
		client, err := hostsSvc.ClientForHost(selectedHost)
		if err != nil || client == nil {
			// fallback to hosts view with error
			w.SetContent(container.NewBorder(
				statsLabel,
				nil, nil, nil,
				hostsView.content(),
			))
			return
		}

		unitsSvc.client = client
		containersSvc.client = client

		startStatsRefresh()

		// If logs view is active, show it instead
		if logsView != nil {
			w.SetContent(container.NewBorder(
				statsLabel,
				nil, nil, nil,
				logsView.content(),
			))
			logsView.start()
			w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
				if ev.Name == fyne.KeyF5 {
					logsView = nil
					rebuildContent()
				}
				if ev.Name == fyne.KeyEscape {
					logsView.stopStream()
					logsView = nil
					rebuildContent()
				}
			})
			return
		}
		if containerLogsView != nil {
			w.SetContent(container.NewBorder(
				statsLabel,
				nil, nil, nil,
				containerLogsView.content(),
			))
			containerLogsView.start()
			w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
				if ev.Name == fyne.KeyF5 {
					containerLogsView = nil
					rebuildContent()
				}
				if ev.Name == fyne.KeyEscape {
					containerLogsView.stopStream()
					containerLogsView = nil
					rebuildContent()
				}
			})
			return
		}

		// Build tab content based on current state
		var unitsContent fyne.CanvasObject
		var containersContent fyne.CanvasObject

		if unitsView == nil {
			unitsView = newUnitsView(w, selectedHost, unitsSvc, hostRef, func(u types.Unit) {
				logsView = newLogsView(w, unitsSvc, hostRef, u.Name, func() {
					logsView = nil
					rebuildContent()
				})
				rebuildContent()
			})
		} else {
			unitsView.svc = unitsSvc
			unitsView.hostRef = hostRef
			unitsView.refresh()
		}
		unitsContent = unitsView.content()

		if containersView == nil {
			containersView = newContainersView(w, selectedHost, containersSvc, hostRef, func(c types.Container) {
				containerLogsView = newContainerLogsView(w, containersSvc, hostRef, c.ID, func() {
					containerLogsView = nil
					rebuildContent()
				})
				rebuildContent()
			})
		} else {
			containersView.svc = containersSvc
			containersView.hostRef = hostRef
			containersView.refresh()
		}
		containersContent = containersView.content()

		// Tab container for systemd/Docker
		tabs := container.NewAppTabs(
			container.NewTabItemWithIcon("systemd Logs", theme.InfoIcon(), unitsContent),
			container.NewTabItemWithIcon("Docker Logs", theme.StorageIcon(), containersContent),
		)
		tabs.SetTabLocation(container.TabLocationTop)

		w.SetContent(container.NewBorder(
			statsLabel,
			nil, nil, nil,
			tabs,
		))

		w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
			if ev.Name == fyne.KeyF5 {
				if currentState == stateUnits && unitsView != nil {
					unitsView.refresh()
				} else if currentState == stateContainers && containersView != nil {
					containersView.refresh()
				}
			}
			if ev.Name == fyne.KeyEscape {
				// Escape does nothing at top level
			}
		})
	}

	// Initial load
	rebuildContent()

	w.SetCloseIntercept(func() {
		stopStatsRefresh()
		if logsView != nil {
			logsView.stopStream()
		}
		if containerLogsView != nil {
			containerLogsView.stopStream()
		}
		w.Close()
	})

	w.ShowAndRun()
}
