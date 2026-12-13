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
	colName   = 0
	colLoad   = 1
	colActive = 2
	colSub    = 3
	colDescr  = 4
)

var unitColumns = []string{"Name", "Load", "Active", "Sub", "Description"}
var unitColumnWidths = []float32{220, 90, 90, 90, 400}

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
	v.filterEntry.SetPlaceHolder("Filter (name/description)…")
	v.filterEntry.OnChanged = func(s string) {
		v.filterText = strings.ToLower(strings.TrimSpace(s))
		v.applyFilter()
	}
	v.filterEntry.OnSubmitted = func(s string) {
		v.win.Canvas().Focus(v.table)
	}

	v.refreshBtn = widget.NewButton("Refresh", func() { v.refresh() })

	v.table = widget.NewTable(
		func() (int, int) {
			v.mu.Lock()
			n := len(v.filtered)
			v.mu.Unlock()
			return n + 1, len(unitColumns)
		},
		func() fyne.CanvasObject { return widget.NewRichText() },
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			cell := obj.(*widget.RichText)
			cell.Scroll = fyne.ScrollNone
			if id.Row == 0 {
				cell.Segments = headerSegments(unitColumns[id.Col])
				return
			}
			v.mu.Lock()
			unit := v.filtered[id.Row-1]
			v.mu.Unlock()
			cell.Segments = v.unitSegments(unit, id.Col)
		},
	)
	v.table.OnSelected = func(id widget.TableCellID) {
		if id.Row == 0 {
			return
		}
		v.mu.Lock()
		unit := v.filtered[id.Row-1]
		v.mu.Unlock()
		if v.onUnitSelect != nil {
			v.onUnitSelect(unit)
		}
	}
	for i, w := range unitColumnWidths {
		v.table.SetColumnWidth(i, w)
	}

	topBar := container.NewBorder(nil, nil, v.refreshBtn, nil,
		container.NewHBox(v.filterEntry, v.countsLabel))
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
			v.rows = units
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
	case colLoad:
		return seg(loadStateString(u.LoadState), base)
	case colActive:
		return colored(activeStateString(u.ActiveState), u.ColorKey())
	case colSub:
		return colored(subStateString(u.SubState), u.ColorKey())
	case colDescr:
		return seg(u.Description, base)
	}
	return nil
}

func loadStateString(s types.UnitLoadState) string {
	switch s {
	case types.LoadStateLoaded:
		return "loaded"
	case types.LoadStateNotFound:
		return "not-found"
	case types.LoadStateBadSetting:
		return "bad-setting"
	case types.LoadStateError:
		return "error"
	case types.LoadStateMasked:
		return "masked"
	default:
		return "unknown"
	}
}

func activeStateString(s types.UnitActiveState) string {
	switch s {
	case types.ActiveStateActive:
		return "active"
	case types.ActiveStateReloading:
		return "reloading"
	case types.ActiveStateInactive:
		return "inactive"
	case types.ActiveStateFailed:
		return "failed"
	case types.ActiveStateActivating:
		return "activating"
	case types.ActiveStateDeactivating:
		return "deactivating"
	case types.ActiveStateMaintenance:
		return "maintenance"
	default:
		return "unknown"
	}
}

func subStateString(s types.UnitSubState) string {
	switch s {
	case types.SubStateRunning:
		return "running"
	case types.SubStateExited:
		return "exited"
	case types.SubStateDead:
		return "dead"
	case types.SubStateFailed:
		return "failed"
	case types.SubStateAutoRestart:
		return "auto-restart"
	case types.SubStateInactive:
		return "inactive"
	case types.SubStateActivating:
		return "activating"
	case types.SubStateDeactivating:
		return "deactivating"
	case types.SubStatePreStart:
		return "pre-start"
	case types.SubStateStartPre:
		return "start-pre"
	case types.SubStateStart:
		return "start"
	case types.SubStateStartPost:
		return "start-post"
	case types.SubStateStop:
		return "stop"
	case types.SubStateStopPost:
		return "stop-post"
	case types.SubStateReload:
		return "reload"
	case types.SubStateReloadPost:
		return "reload-post"
	default:
		return "unknown"
	}
}
