package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/eneso/s9s-core/pkg/types"
)

type logsView struct {
	win      fyne.Window
	svc      *UnitsService
	hostRef  types.HostRef
	unitName string
	onBack   func()

	logContent    *widget.RichText
	followBtn     *widget.Button
	pauseBtn      *widget.Button
	exportBtn     *widget.Button
	openDirBtn    *widget.Button
	statusLabel   *widget.Label
	lastExportDir string

	stream    types.SystemdLogStream
	cancel    context.CancelFunc
	following bool
	paused    bool
	mu        sync.Mutex
	entries   []*types.StreamLogsResponse
	tailLines int32
}

func newLogsView(w fyne.Window, svc *UnitsService, hostRef types.HostRef, unitName string, onBack func()) *logsView {
	return &logsView{
		win:       w,
		svc:       svc,
		hostRef:   hostRef,
		unitName:  unitName,
		onBack:    onBack,
		tailLines: 200,
	}
}

func (v *logsView) content() fyne.CanvasObject {
	v.logContent = widget.NewRichText()
	v.logContent.Wrapping = fyne.TextWrapWord
	v.logContent.Scroll = fyne.ScrollBoth
	v.logContent.Segments = nil

	v.followBtn = widget.NewButton("Follow", func() { v.toggleFollow() })
	v.followBtn.Importance = widget.HighImportance

	v.pauseBtn = widget.NewButton("Pause", func() { v.togglePause() })
	v.pauseBtn.Importance = widget.MediumImportance
	v.pauseBtn.Disable()

	v.exportBtn = widget.NewButton("Export…", func() { v.exportLogs() })
	v.exportBtn.Importance = widget.LowImportance

	v.openDirBtn = widget.NewButton("Open Directory", func() { v.openExportDir() })
	v.openDirBtn.Importance = widget.LowImportance

	v.statusLabel = widget.NewLabel("connecting…")
	v.statusLabel.Alignment = fyne.TextAlignTrailing

	controls := container.NewBorder(nil, nil, nil, nil,
		container.NewHBox(v.followBtn, v.pauseBtn, widget.NewSeparator(), v.exportBtn, v.openDirBtn, v.statusLabel))

	backBtn := widget.NewButton("← Back", func() {
		v.stopStream()
		if v.onBack != nil {
			v.onBack()
		}
	})
	backBtn.Importance = widget.LowImportance

	header := container.NewBorder(nil, nil, backBtn, nil, controls)
	body := container.NewBorder(header, nil, nil, nil,
		container.NewScroll(v.logContent))
	return body
}

func (v *logsView) start() {
	v.toggleFollow() // starts following by default
}

func (v *logsView) toggleFollow() {
	v.mu.Lock()
	if v.following {
		v.stopStreamLocked()
		v.following = false
		v.followBtn.SetText("Follow")
		v.followBtn.Importance = widget.HighImportance
		v.pauseBtn.Disable()
		v.statusLabel.SetText("stopped")
		v.mu.Unlock()
		return
	}
	v.following = true
	v.paused = false
	v.followBtn.SetText("Stop")
	v.followBtn.Importance = widget.DangerImportance
	v.pauseBtn.Enable()
	v.pauseBtn.SetText("Pause")
	v.mu.Unlock()

	v.statusLabel.SetText("connecting… (newest at top)")
	go v.runStream()
}

func (v *logsView) togglePause() {
	v.mu.Lock()
	if !v.following {
		v.mu.Unlock()
		return
	}
	v.paused = !v.paused
	if v.paused {
		v.pauseBtn.SetText("Resume")
		v.statusLabel.SetText("paused")
	} else {
		v.pauseBtn.SetText("Pause")
		v.statusLabel.SetText("streaming… (newest at top)")
	}
	v.mu.Unlock()
}

func (v *logsView) stopStream() {
	v.mu.Lock()
	v.stopStreamLocked()
	v.mu.Unlock()
}

func (v *logsView) stopStreamLocked() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	if v.stream != nil {
		v.stream.CloseSend()
		v.stream = nil
	}
	v.following = false
	v.paused = false
}

func (v *logsView) runStream() {
	ctx, cancel := context.WithCancel(context.Background())
	v.mu.Lock()
	v.cancel = cancel
	v.mu.Unlock()

	stream, err := v.svc.StreamLogs(ctx, v.hostRef, v.unitName, true, v.tailLines, nil)
	if err != nil {
		fyne.Do(func() {
			v.statusLabel.SetText("error: " + err.Error())
			v.followBtn.SetText("Follow")
			v.followBtn.Importance = widget.HighImportance
			v.pauseBtn.Disable()
		})
		return
	}

	v.mu.Lock()
	v.stream = stream
	v.mu.Unlock()

	fyne.Do(func() {
		v.statusLabel.SetText("streaming… (newest at top)")
	})

	for {
		v.mu.Lock()
		paused := v.paused
		following := v.following
		v.mu.Unlock()

		if !following {
			return
		}
		if paused {
			time.Sleep(200 * time.Millisecond)
			continue
		}

		resp, err := stream.Recv()
		if err != nil {
			fyne.Do(func() {
				v.statusLabel.SetText("stream ended: " + err.Error())
				v.followBtn.SetText("Follow")
				v.followBtn.Importance = widget.HighImportance
				v.pauseBtn.Disable()
			})
			return
		}

		if resp.StreamEnded {
			fyne.Do(func() {
				v.statusLabel.SetText("stream ended: " + resp.EndReason)
				v.followBtn.SetText("Follow")
				v.followBtn.Importance = widget.HighImportance
				v.pauseBtn.Disable()
			})
			return
		}

		if resp.Entry != nil {
			v.addEntry(resp)
		}
	}
}

func (v *logsView) addEntry(resp *types.StreamLogsResponse) {
	e := resp.Entry
	v.mu.Lock()
	v.entries = append(v.entries, resp)
	// keep last 5000 entries to bound memory (entries stay chronological for export)
	if len(v.entries) > 5000 {
		v.entries = v.entries[len(v.entries)-5000:]
	}
	v.mu.Unlock()

	color := priorityColorName(e.Priority)
	ts := e.Timestamp.Format("15:04:05")
	msg := fmt.Sprintf("%s [%s] %s", ts, priorityLabel(e.Priority), e.Message)

	fyne.Do(func() {
		// Prepend new segment so newest logs appear at the top.
		// This avoids needing auto-scroll: new entries appear where the user is looking.
		newSeg := widget.RichTextSegment(&widget.TextSegment{
			Text: msg + "\n",
			Style: widget.RichTextStyle{
				SizeName:  theme.SizeNameCaptionText,
				TextStyle: fyne.TextStyle{Monospace: true},
				ColorName: color,
			},
		})
		v.logContent.Segments = append([]widget.RichTextSegment{newSeg}, v.logContent.Segments...)

		// Trim from the end (oldest entries in reverse order) to bound memory
		if len(v.logContent.Segments) > 5000 {
			v.logContent.Segments = v.logContent.Segments[:5000]
		}

		v.logContent.Refresh()
	})
}

func priorityLabel(p int32) string {
	switch {
	case p <= 3:
		return "ERR"
	case p == 4:
		return "WARN"
	case p == 5:
		return "NOTICE"
	case p == 6:
		return "INFO"
	case p == 7:
		return "DEBUG"
	default:
		return fmt.Sprintf("PRI(%d)", p)
	}
}

func priorityColorName(p int32) fyne.ThemeColorName {
	switch {
	case p <= 3: // emerg, alert, crit, err
		return theme.ColorNameError
	case p == 4: // warning
		return theme.ColorNameWarning
	case p == 7: // debug
		return theme.ColorNameDisabled
	default: // notice, info
		return theme.ColorNameForeground
	}
}

func (v *logsView) exportLogs() {
	v.mu.Lock()
	entries := make([]*types.StreamLogsResponse, len(v.entries))
	copy(entries, v.entries)
	v.mu.Unlock()

	if len(entries) == 0 {
		dialog.ShowInformation("Export", "No log entries to export", v.win)
		return
	}

	// Generate filename: serviceName-timestamp.log
	timestamp := time.Now().Format("20060102-150405")
	filename := fmt.Sprintf("%s-%s.log", v.unitName, timestamp)

	// Save to ~/logs/ directory
	homeDir, err := os.UserHomeDir()
	if err != nil {
		dialog.ShowError(fmt.Errorf("cannot determine home directory: %w", err), v.win)
		return
	}

	logsDir := filepath.Join(homeDir, "logs")
	if err := os.MkdirAll(logsDir, 0755); err != nil {
		dialog.ShowError(fmt.Errorf("cannot create logs directory: %w", err), v.win)
		return
	}

	filePath := filepath.Join(logsDir, filename)
	file, err := os.Create(filePath)
	if err != nil {
		dialog.ShowError(fmt.Errorf("cannot create file: %w", err), v.win)
		return
	}
	defer file.Close()

	for _, resp := range entries {
		if resp.Entry != nil {
			e := resp.Entry
			ts := e.Timestamp.Format("2006-01-02 15:04:05")
			line := fmt.Sprintf("%s [%s] %s\n", ts, priorityLabel(e.Priority), e.Message)
			file.Write([]byte(line))
		}
	}

	// Track export directory and enable the button
	v.lastExportDir = logsDir
	v.openDirBtn.Enable()

	// Show success dialog with "Open Directory" button
	dialog.ShowCustom("Export", "OK", v.makeExportSuccessDialog(filePath), v.win)
}

func (v *logsView) makeExportSuccessDialog(filePath string) fyne.CanvasObject {
	label := widget.NewLabel(fmt.Sprintf("Logs exported to:\n%s", filePath))
	label.Wrapping = fyne.TextWrapWord

	openBtn := widget.NewButton("Open Directory", func() {
		v.openExportDir()
	})
	openBtn.Importance = widget.MediumImportance

	return container.NewVBox(label, openBtn)
}

func (v *logsView) openExportDir() {
	dir := v.lastExportDir
	if dir == "" {
		// Default to ~/logs/ if no export has happened yet
		homeDir, err := os.UserHomeDir()
		if err != nil {
			dialog.ShowError(fmt.Errorf("cannot determine home directory: %w", err), v.win)
			return
		}
		dir = filepath.Join(homeDir, "logs")
		// Create the directory if it doesn't exist
		if err := os.MkdirAll(dir, 0755); err != nil {
			dialog.ShowError(fmt.Errorf("cannot create logs directory: %w", err), v.win)
			return
		}
	}

	// Use xdg-open on Linux to open the directory in file manager
	cmd := exec.Command("xdg-open", dir)
	if err := cmd.Start(); err != nil {
		dialog.ShowError(fmt.Errorf("cannot open directory: %w", err), v.win)
	}
}
