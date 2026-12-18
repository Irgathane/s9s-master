package main

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/eneso/s9s-core/pkg/types"
)

const (
	conColName    = 0
	conColImage   = 1
	conColState   = 2
	conColStatus  = 3
	conColPorts   = 4
	conColCreated = 5
)

var containerColumns = []string{"Name", "Image", "State", "Status", "Ports", "Created"}
var containerColumnWidths = []float32{180, 160, 90, 100, 180, 120}

type containersView struct {
	win               fyne.Window
	hostName          string
	svc               *ContainersService
	hostRef           types.HostRef
	onContainerSelect func(types.Container) // callback when a row is selected

	table       *widget.Table
	filterEntry *widget.Entry
	countsLabel *widget.Label
	refreshBtn  *widget.Button

	rows       []types.Container
	filtered   []types.Container
	filterText string
	checking   bool
	mu         sync.Mutex
}

func newContainersView(w fyne.Window, hostName string, svc *ContainersService, hostRef types.HostRef, onSelect func(types.Container)) *containersView {
	return &containersView{
		win:               w,
		hostName:          hostName,
		svc:               svc,
		hostRef:           hostRef,
		onContainerSelect: onSelect,
	}
}

func (v *containersView) content() fyne.CanvasObject {
	v.countsLabel = widget.NewLabel("loading…")
	v.countsLabel.Alignment = fyne.TextAlignTrailing

	v.filterEntry = widget.NewEntry()
	v.filterEntry.SetPlaceHolder("Filter (name/image/status)…")
	v.filterEntry.OnChanged = func(s string) {
		v.filterText = strings.ToLower(strings.TrimSpace(s))
		v.applyFilter()
	}
	v.filterEntry.OnSubmitted = func(s string) {
		v.win.Canvas().Focus(v.table)
	}

	v.refreshBtn = widget.NewButton("Refresh", func() { v.refresh() })

	// Native sticky header (ShowHeaderRow) instead of a hand-rolled data row 0:
	// a scrolling table re-draws the inline row-0 copy at each scroll offset,
	// duplicating the column titles. Length() returns only data rows.
	v.table = widget.NewTable(
		func() (int, int) {
			v.mu.Lock()
			n := len(v.filtered)
			v.mu.Unlock()
			return n, len(containerColumns)
		},
		func() fyne.CanvasObject { return widget.NewRichText() },
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			cell := obj.(*widget.RichText)
			cell.Scroll = fyne.ScrollNone
			v.mu.Lock()
			c := v.filtered[id.Row]
			v.mu.Unlock()
			cell.Segments = v.containerSegments(c, id.Col)
			cell.Refresh() // pooled template reuse: clear RichText layout cache
		},
	)
	v.table.ShowHeaderRow = true
	v.table.ShowHeaderColumn = false
	v.table.CreateHeader = func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.TextStyle = fyne.TextStyle{Bold: true}
		return l
	}
	v.table.UpdateHeader = func(id widget.TableCellID, obj fyne.CanvasObject) {
		if id.Row < 0 && id.Col >= 0 && id.Col < len(containerColumns) {
			obj.(*widget.Label).SetText(containerColumns[id.Col])
		}
	}
	v.table.OnSelected = func(id widget.TableCellID) {
		if id.Row < 0 {
			return
		}
		v.mu.Lock()
		c := v.filtered[id.Row]
		v.mu.Unlock()
		if v.onContainerSelect != nil {
			v.onContainerSelect(c)
		}
	}
	for i, w := range containerColumnWidths {
		v.table.SetColumnWidth(i, w)
	}

	filterBox := newFixedWidth(v.filterEntry, 220)
	topBar := container.NewBorder(nil, nil, v.refreshBtn, nil,
		container.NewHBox(filterBox, v.countsLabel))
	body := container.NewBorder(topBar, nil, nil, nil, v.table)

	v.refresh()
	return body
}

func (v *containersView) refresh() {
	if v.checking {
		return
	}
	v.checking = true
	v.refreshBtn.Disable()
	v.countsLabel.SetText("loading…")

	go func() {
		ctx := context.Background()
		containers, err := v.svc.ListContainers(ctx, v.hostRef, true)
		fyne.Do(func() {
			v.checking = false
			v.refreshBtn.Enable()
			if err != nil {
				v.countsLabel.SetText("error: " + err.Error())
				return
			}
			v.mu.Lock()
			v.rows = containers
			v.applyFilterLocked()
			v.mu.Unlock()
			v.updateCounts()
			v.table.Refresh()
		})
	}()
}

func (v *containersView) applyFilter() {
	v.mu.Lock()
	v.applyFilterLocked()
	v.mu.Unlock()
	v.updateCounts()
	v.table.Refresh()
}

func (v *containersView) applyFilterLocked() {
	if v.filterText == "" {
		v.filtered = v.rows
		return
	}
	filtered := make([]types.Container, 0, len(v.rows))
	for _, c := range v.rows {
		name := strings.ToLower(c.Name)
		image := strings.ToLower(c.Image)
		status := strings.ToLower(c.Status)
		if strings.Contains(name, v.filterText) || strings.Contains(image, v.filterText) || strings.Contains(status, v.filterText) {
			filtered = append(filtered, c)
		}
	}
	v.filtered = filtered
}

func (v *containersView) updateCounts() {
	v.mu.Lock()
	defer v.mu.Unlock()

	total := len(v.rows)
	running := 0
	exited := 0
	for _, c := range v.rows {
		if c.IsRunning() {
			running++
		}
		if c.State == types.ContainerStateExited || c.State == types.ContainerStateDead {
			exited++
		}
	}
	v.countsLabel.SetText(fmt.Sprintf("%d containers · %d running · %d exited (showing %d)", total, running, exited, len(v.filtered)))
}

func (v *containersView) containerSegments(c types.Container, col int) []widget.RichTextSegment {
	base := widget.RichTextStyle{SizeName: theme.SizeNameCaptionText}
	colorForState := func(key string) fyne.ThemeColorName {
		switch key {
		case "running":
			return theme.ColorNameSuccess
		case "paused":
			return theme.ColorNameWarning
		case "exited", "dead":
			return theme.ColorNameDisabled
		case "restarting":
			return theme.ColorNameWarning
		default:
			return theme.ColorNameDisabled
		}
	}
	seg := func(text string, style widget.RichTextStyle) []widget.RichTextSegment {
		if text == "" {
			text = "—"
		}
		return []widget.RichTextSegment{&widget.TextSegment{Text: text, Style: style}}
	}
	colored := func(text, key string) []widget.RichTextSegment {
		s := base
		s.ColorName = colorForState(key)
		return seg(text, s)
	}

	// Convert Ports map to string
	portsStr := ""
	for hostPort, containerPort := range c.Ports {
		if portsStr != "" {
			portsStr += ", "
		}
		portsStr += fmt.Sprintf("%s->%s", hostPort, containerPort)
	}

	switch col {
	case conColName:
		return seg(c.Name, base)
	case conColImage:
		return seg(c.Image, base)
	case conColState:
		stateStr := containerStateString(c.State)
		return colored(stateStr, stateStr)
	case conColStatus:
		return seg(c.Status, base)
	case conColPorts:
		return seg(portsStr, base)
	case conColCreated:
		return seg(c.CreatedAt.Format("2006-01-02 15:04:05"), base)
	}
	return nil
}

func containerStateString(s types.ContainerState) string {
	switch s {
	case types.ContainerStateCreated:
		return "created"
	case types.ContainerStateRunning:
		return "running"
	case types.ContainerStatePaused:
		return "paused"
	case types.ContainerStateRestarting:
		return "restarting"
	case types.ContainerStateExited:
		return "exited"
	case types.ContainerStateDead:
		return "dead"
	case types.ContainerStateRemoving:
		return "removing"
	default:
		return "unknown"
	}
}
