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

	var selectedHost string
	var currentHostStats hostStats

	// Views (right pane); nil when not open.
	var unitsView *unitsView
	var containersView *containersView
	var logsView *logsView
	var containerLogsView *containerLogsView

	hostsView := newHostsView(w, hostsSvc)

	statsLabel := widget.NewLabel("Select a host")
	statsLabel.Alignment = fyne.TextAlignLeading
	statsLabel.TextStyle = fyne.TextStyle{Monospace: true}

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

	// rightBox holds whatever the right pane shows; the hosts sidebar on the
	// left is built once and stays visible everywhere.
	rightBox := container.NewStack()
	var rebuildRight func()

	closeLogs := func() {
		if logsView != nil {
			logsView.stopStream()
			logsView = nil
		}
		if containerLogsView != nil {
			containerLogsView.stopStream()
			containerLogsView = nil
		}
	}

	hostsView.onHostSelect = func(name string) {
		if selectedHost != name {
			// Logs and filters from the previous host must not survive a switch.
			closeLogs()
			unitsView = nil
			containersView = nil
		}
		selectedHost = name
		rebuildRight()
	}

	rebuildRight = func() {
		stopStatsRefresh()

		var obj fyne.CanvasObject
		switch {
		case selectedHost == "":
			statsLabel.SetText("Select a host")
			obj = widget.NewLabel("Select a host on the left to browse its units and containers.")
		default:
			client, err := hostsSvc.ClientForHost(selectedHost)
			if err != nil || client == nil {
				statsLabel.SetText(selectedHost + " — unreachable")
				obj = widget.NewLabel("Cannot reach " + selectedHost + ". Check the host row on the left for the error.")
				break
			}
			unitsSvc.client = client
			containersSvc.client = client
			startStatsRefresh()

			hostRef := hostsSvc.HostRef(selectedHost)
			switch {
			case logsView != nil:
				obj = logsView.content()
				logsView.start()
			case containerLogsView != nil:
				obj = containerLogsView.content()
				containerLogsView.start()
			default:
				if unitsView == nil {
					unitsView = newUnitsView(w, selectedHost, unitsSvc, hostRef, func(u types.Unit) {
						logsView = newLogsView(w, unitsSvc, hostRef, u.Name, func() {
							logsView = nil
							rebuildRight()
						})
						rebuildRight()
					})
				}
				if containersView == nil {
					containersView = newContainersView(w, selectedHost, containersSvc, hostRef, func(c types.Container) {
						containerLogsView = newContainerLogsView(w, containersSvc, hostRef, c.ID, func() {
							containerLogsView = nil
							rebuildRight()
						})
						rebuildRight()
					})
				}
				tabs := container.NewAppTabs(
					container.NewTabItemWithIcon("systemd Logs", theme.InfoIcon(), unitsView.content()),
					container.NewTabItemWithIcon("Docker Logs", theme.StorageIcon(), containersView.content()),
				)
				tabs.SetTabLocation(container.TabLocationTop)
				obj = tabs
			}
		}
		rightBox.Objects = []fyne.CanvasObject{obj}
		rightBox.Refresh()
	}

	// One key handler for the whole window: Esc backs out one level
	// (logs -> tabs -> no host), F5 refreshes what is on screen.
	w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		switch ev.Name {
		case fyne.KeyEscape:
			switch {
			case logsView != nil || containerLogsView != nil:
				closeLogs()
				rebuildRight()
			case selectedHost != "":
				selectedHost = ""
				rebuildRight()
			}
		case fyne.KeyF5:
			hostsView.refresh()
			switch {
			case logsView != nil:
				logsView.stopStream()
				logsView.start()
			case containerLogsView != nil:
				containerLogsView.stopStream()
				containerLogsView.start()
			default:
				if unitsView != nil {
					unitsView.refresh()
				}
				if containersView != nil {
					containersView.refresh()
				}
			}
		}
	})

	split := container.NewHSplit(hostsView.content(), container.NewBorder(statsLabel, nil, nil, nil, rightBox))
	split.SetOffset(0.3)
	w.SetContent(split)

	rebuildRight()

	w.SetCloseIntercept(func() {
		stopStatsRefresh()
		closeLogs()
		w.Close()
	})

	w.ShowAndRun()
}
