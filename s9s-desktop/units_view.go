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

// Column indices must match the 0-based id.Col the table passes to
// unitSegments; distinct names avoid clashing with ui.go's colHost/colStatus.
const (
	colName  = 0
	colStat  = 1
	colDescr = 2
)

var unitColumns = []string{"Name", "Status", "Description"}
var unitColumnWidths = []float32{220, 100, 320}

type unitsView struct {
	win          fyne.Window
	hostName     string
	svc          *UnitsService
	hostRef      types.HostRef
	onUnitSelect func(unit types.Unit)

	table       *widget.Table
	filterEntry *widget.Entry
	countsLabel *widget.Label
	refreshBtn  *widget.Button

	rows       []types.Unit
	filtered   []types.Unit
	filterText string
	checking   bool
	mu         sync.Mutex
}

func newUnitsView(w fyne.Window, hostName string, svc *UnitsService, hostRef types.HostRef, onSelect func(types.Unit)) *unitsView {
	return &unitsView{
		win:          w,
		hostName:     hostName,
		svc:          svc,
		hostRef:      hostRef,
		onUnitSelect: onSelect,
	}
}

func (v *unitsView) content() fyne.CanvasObject {
	v.countsLabel = widget.NewLabel("loading…")
	v.countsLabel.Alignment = fyne.TextAlignTrailing

	v.filterEntry = widget.NewEntry()
	v.filterEntry.SetPlaceHolder("Filter Services…")
	v.filterEntry.OnChanged = func(s string) {
		v.filterText = strings.ToLower(strings.TrimSpace(s))
		v.applyFilter()
	}
	v.filterEntry.OnSubmitted = func(s string) {
		v.win.Canvas().Focus(v.table)
	}

	v.refreshBtn = widget.NewButton("Refresh", func() { v.refresh() })

	// Use Fyne's native sticky header (ShowHeaderRow) instead of hand-rolling
	// the header into data row 0: a scrolling table re-draws an inline row-0
	// copy at each scroll offset, so "Name/Status/Description" reappeared as
	// the owner scrolled (owner screenshot, 2026-12-17). The native header
	// sticks to the top and never duplicates. Length() therefore returns only
	// the data rows, and the native header owns the column labels.
	v.table = widget.NewTable(
		func() (int, int) {
			v.mu.Lock()
			n := len(v.filtered)
			v.mu.Unlock()
			return n, len(unitColumns)
		},
		func() fyne.CanvasObject { return widget.NewRichText() },
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			cell := obj.(*widget.RichText)
			cell.Scroll = fyne.ScrollNone
			v.mu.Lock()
			unit := v.filtered[id.Row]
			v.mu.Unlock()
			cell.Segments = v.unitSegments(unit, id.Col)
			// Pooled templates are reused across different rows; RichText caches
			// its layout in minCache/visualCache, so without Refresh() a reused
			// cell keeps rendering stale (or blank) segments after a filter.
			cell.Refresh()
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
		if id.Row < 0 && id.Col >= 0 && id.Col < len(unitColumns) {
			obj.(*widget.Label).SetText(unitColumns[id.Col])
		}
	}
	v.table.OnSelected = func(id widget.TableCellID) {
		if id.Row < 0 {
			return
		}
		v.mu.Lock()
		unit := v.filtered[id.Row]
		v.mu.Unlock()
		if v.onUnitSelect != nil {
			v.onUnitSelect(unit)
		}
	}

	for i, w := range unitColumnWidths {
		v.table.SetColumnWidth(i, w)
	}

	// Wrap the filter entry in a fixed-width widget so the "Filter Services…"
	// placeholder is fully visible; in a plain HBox the entry collapses to its
	// narrow MinSize and the counts label steals the space (owner, 2026-12-17).
	filterBox := newFixedWidth(v.filterEntry, 220)
	topBar := container.NewBorder(nil, nil, v.refreshBtn, nil,
		container.NewHBox(filterBox, v.countsLabel))
	body := container.NewBorder(topBar, nil, nil, nil, v.table)

	v.refresh()
	return body
}

func (v *unitsView) refresh() {
	if v.checking {
		return
	}
	v.checking = true
	v.refreshBtn.Disable()
	v.countsLabel.SetText("loading…")

	go func() {
		ctx := context.Background()
		units, err := v.svc.ListUnits(ctx, v.hostRef, true)
		fyne.Do(func() {
			v.checking = false
			v.refreshBtn.Enable()
			if err != nil {
				v.countsLabel.SetText("error: " + err.Error())
				return
			}
			v.mu.Lock()
			v.rows = filterSystemUnits(units)
			v.applyFilterLocked()
			v.mu.Unlock()
			v.updateCounts()
			v.table.Refresh()
		})
	}()
}

func (v *unitsView) applyFilter() {
	v.mu.Lock()
	v.applyFilterLocked()
	v.mu.Unlock()
	v.updateCounts()
	v.table.Refresh()
}

func (v *unitsView) applyFilterLocked() {
	if v.filterText == "" {
		v.filtered = v.rows
		return
	}
	filtered := make([]types.Unit, 0, len(v.rows))
	for _, u := range v.rows {
		name := strings.ToLower(u.Name)
		descr := strings.ToLower(u.Description)
		if strings.Contains(name, v.filterText) || strings.Contains(descr, v.filterText) {
			filtered = append(filtered, u)
		}
	}
	v.filtered = filtered
}

func (v *unitsView) updateCounts() {
	v.mu.Lock()
	defer v.mu.Unlock()

	total := len(v.rows)
	running := 0
	failed := 0
	for _, u := range v.rows {
		if u.IsRunning() {
			running++
		}
		if u.IsFailed() {
			failed++
		}
	}
	v.countsLabel.SetText(fmt.Sprintf("%d units · %d running · %d failed (showing %d)", total, running, failed, len(v.filtered)))
}

func (v *unitsView) unitSegments(u types.Unit, col int) []widget.RichTextSegment {
	base := widget.RichTextStyle{SizeName: theme.SizeNameCaptionText}
	colorForState := func(key string) fyne.ThemeColorName {
		switch key {
		case "running":
			return theme.ColorNameSuccess
		case "failed":
			return theme.ColorNameError
		case "activating":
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

	switch col {
	case colName:
		return seg(u.Name, base)
	case colStat:
		if u.IsRunning() {
			return colored("running", "running")
		}
		if u.IsFailed() {
			return colored("failed", "failed")
		}
		return colored("inactive", "default")
	case colDescr:
		return seg(u.Description, base)
	}
	return nil
}

// filterSystemUnits keeps only the unit types the owner cares about —
// services, sockets, and timers — and hides kernel/device/mount noise
// (.device, .mount, .swap, .target, .slice, .path, .automount, …).
func filterSystemUnits(units []types.Unit) []types.Unit {
	filtered := make([]types.Unit, 0, len(units))
	for _, u := range units {
		if isRunnableUnit(u.Name) {
			filtered = append(filtered, u)
		}
	}
	return filtered
}

func isRunnableUnit(name string) bool {
	return strings.HasSuffix(name, ".service") ||
		strings.HasSuffix(name, ".socket") ||
		strings.HasSuffix(name, ".timer")
}
