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

	logger, _ := setupLogging()
	logStartup(logger, *configPath)
	// Catch panics in the main goroutine so the stack trace lands in the log.
	defer logPanic("main")

	a := app.New()
	w := a.NewWindow("s9s")
	w.Resize(fyne.NewSize(1200, 720))

	// Set window icon - try installed location first, then local file
	iconPaths := []string{
		"/usr/share/icons/hicolor/256x256/apps/s9s.png",
		"s9s-icon.png",
	}
	for _, path := range iconPaths {
		if icon, err := fyne.LoadResourceFromPath(path); err == nil {
			w.SetIcon(icon)
			break
		}
	}

	hostsSvc := NewHostsService(*configPath)
	unitsSvc := NewUnitsService(nil)
	containersSvc := NewContainersService(nil)

	var selectedHost string
	var currentHostStats hostStats
	var selectedHostDockerAvailable bool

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

		// Capture the ticker in a local so the goroutine reads a stable value.
		// stopStatsRefresh reassigns the shared statsTicker to nil on switch;
		// without this snapshot the running goroutine would deref a nil ticker
		// and crash (owner-observed crash on tab/host switch, 2026-12-17).
		ticker := time.NewTicker(3 * time.Second)
		statsTicker = ticker
		logEvent(logger, "stats refresh started", "host", selectedHost)
		go func() {
			defer logEvent(logger, "stats ticker goroutine exited", "host", selectedHost)
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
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
		logEvent(logger, "stats refresh stopped", "host", selectedHost)
	}

	fetchAndUpdateStats = func(ctx context.Context) {
		if selectedHost == "" {
			return
		}
		client, err := hostsSvc.ClientForHost(selectedHost)
		if err != nil || client == nil {
			logEvent(logger, "stats fetch: no client", "host", selectedHost, "err", err)
			return
		}
		resp, err := client.HealthCheck(ctx, &types.HealthCheckRequest{})
		if err != nil || resp.Info.Hostname == "" {
			logEvent(logger, "stats fetch: healthcheck failed", "host", selectedHost, "err", err)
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
		logEvent(logger, "host selected", "host", name, "previous", selectedHost)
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
		logEvent(logger, "rebuildRight begin", "host", selectedHost,
			"logs", logsView != nil, "containerLogs", containerLogsView != nil)
		stopStatsRefresh()

		var obj fyne.CanvasObject
		switch {
		case selectedHost == "":
			statsLabel.SetText("Select a host")
			obj = widget.NewLabel("Select a host on the left to browse its units and containers.")
		default:
			client, err := hostsSvc.ClientForHost(selectedHost)
			if err != nil || client == nil {
				logError(logger, "rebuildRight: client unavailable", err, "host", selectedHost)
				statsLabel.SetText(selectedHost + " — unreachable")
				obj = widget.NewLabel("Cannot reach " + selectedHost + ". Check the host row on the left for the error.")
				break
			}
			unitsSvc.client = client
			containersSvc.client = client
			startStatsRefresh()

			// Use cached Docker availability from initial host list check
			if status, ok := hostsSvc.HostStatus(selectedHost); ok {
				selectedHostDockerAvailable = status.DockerAvailable
			} else {
				selectedHostDockerAvailable = false
			}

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
						containerLogsView = newContainerLogsView(w, containersSvc, hostRef, c.Name, func() {
							containerLogsView = nil
							rebuildRight()
						})
						rebuildRight()
					})
				}
				
				// Build tabs - only show Docker tab if Docker is available on this host
				tabItems := []*container.TabItem{
					container.NewTabItemWithIcon("systemd Logs", theme.InfoIcon(), unitsView.content()),
				}
				if selectedHostDockerAvailable {
					tabItems = append(tabItems, 
						container.NewTabItemWithIcon("Docker Logs", theme.StorageIcon(), containersView.content()),
					)
				}
				tabs := container.NewAppTabs(tabItems...)
				tabs.SetTabLocation(container.TabLocationTop)
				obj = tabs
			}
		}
		rightBox.Objects = []fyne.CanvasObject{obj}
		rightBox.Refresh()
		logEvent(logger, "rebuildRight end", "host", selectedHost)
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

	// Fixed 360px sidebar: Border with a constant-width left slot replaces
	// HSplit, so there is no drag divider and the hosts table cannot paint
	// over the right pane (owner click-test, 2026-12-17).
	sidebar := newFixedWidth(hostsView.content(), 360)
	right := container.NewBorder(statsLabel, nil, nil, nil, rightBox)
	w.SetContent(container.NewBorder(nil, nil, sidebar, nil, right))

	rebuildRight()

	w.SetCloseIntercept(func() {
		stopStatsRefresh()
		closeLogs()
		w.Close()
	})

	// Set window icon again right before showing to ensure it persists
	// after content changes
	for _, path := range []string{
		"/usr/share/icons/hicolor/256x256/apps/s9s.png",
		"s9s-icon.png",
	} {
		if icon, err := fyne.LoadResourceFromPath(path); err == nil {
			w.SetIcon(icon)
			break
		}
	}

	w.ShowAndRun()
}
