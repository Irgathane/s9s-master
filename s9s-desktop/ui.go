package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// hostColumns are the table columns, in order. Widths sum to 330 so the
// table fits the fixed 360px sidebar; details like OS/uptime/agent do not
// fit there.
var hostColumns = []string{"Host", "Status", "Info"}

// hostColumnWidths mirror hostColumns.
var hostColumnWidths = []float32{100, 70, 160}

const (
	colHost   = 0
	colStatus = 1
	colInfo   = 2
)

type hostsView struct {
	win          fyne.Window
	svc          *HostsService
	table        *widget.Table
	banner       *widget.RichText
	summary      *widget.Label
	refreshBtn   *widget.Button
	onHostSelect func(name string)

	rows     []HostStatus
	checking bool
}

func newHostsView(w fyne.Window, svc *HostsService) *hostsView {
	return &hostsView{win: w, svc: svc}
}

func (v *hostsView) content() fyne.CanvasObject {
	v.banner = widget.NewRichText()
	v.banner.Wrapping = fyne.TextWrapWord
	v.summary = widget.NewLabel("checking…")
	v.summary.Alignment = fyne.TextAlignTrailing
	v.refreshBtn = widget.NewButton("Refresh", func() { v.refresh() })

	// Native sticky header (ShowHeaderRow) instead of a hand-rolled data row 0:
	// consistent with the units/containers tables and immune to the scroll
	// header-duplication bug. Length() returns only data rows.
	v.table = widget.NewTable(
		func() (int, int) {
			return len(v.rows), len(hostColumns)
		},
		func() fyne.CanvasObject { return widget.NewRichText() },
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			cell := obj.(*widget.RichText)
			cell.Scroll = fyne.ScrollNone
			cell.Segments = v.hostSegments(v.rows[id.Row], id.Col)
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
		if id.Row < 0 && id.Col >= 0 && id.Col < len(hostColumns) {
			obj.(*widget.Label).SetText(hostColumns[id.Col])
		}
	}
	v.table.OnSelected = func(id widget.TableCellID) {
		if id.Row < 0 || v.onHostSelect == nil {
			return
		}
		v.onHostSelect(v.rows[id.Row].Name)
	}
	for i, w := range hostColumnWidths {
		v.table.SetColumnWidth(i, w)
	}

	bar := container.NewBorder(nil, nil, widget.NewLabel(""), nil,
		container.NewHBox(v.refreshBtn, v.summary))
	body := container.NewBorder(bar, nil, nil, nil, v.table)

	v.showConfigProblem()
	// Hosts must be visible at startup, not only after a manual Refresh.
	v.refresh()
	return container.NewBorder(nil, v.banner, nil, nil, body)
}

// showConfigProblem renders (or clears) the yellow config banner. A missing or
// broken config is never fatal: the window opens with an explanation.
func (v *hostsView) showConfigProblem() {
	if msg := v.svc.ConfigError(); msg != "" {
		v.setBanner(fmt.Sprintf("Config problem: %s — expected a valid hosts config at %s", msg, v.svc.ConfigPath()), theme.ColorNameWarning)
		return
	}
	v.banner.Segments = nil
	v.banner.Refresh()
}

func (v *hostsView) setBanner(text string, c fyne.ThemeColorName) {
	v.banner.Segments = []widget.RichTextSegment{
		&widget.TextSegment{Text: text, Style: widget.RichTextStyle{ColorName: c}},
	}
	v.banner.Refresh()
}

// refresh checks every host concurrently. While a check runs the button is
// disabled so the owner cannot spam it; one dead host never blocks the others.
func (v *hostsView) refresh() {
	if v.checking {
		return
	}
	v.checking = true
	v.refreshBtn.Disable()
	v.summary.SetText("checking…")

	go func() {
		rows := v.svc.ListHosts()
		fyne.Do(func() {
			v.rows = rows
			v.checking = false
			v.refreshBtn.Enable()

			healthy := 0
			for _, r := range rows {
				if r.Healthy {
					healthy++
				}
			}
			v.summary.SetText(fmt.Sprintf("%d hosts · %d healthy · %d down", len(rows), healthy, len(rows)-healthy))
			v.table.Refresh()
		})
	}()
}

// hostSegments renders one cell of a host row. A down host shows its error
// text in the Info column so the reason stays visible without a tooltip;
// healthy rows show the real hostname there.
func (v *hostsView) hostSegments(st HostStatus, col int) []widget.RichTextSegment {
	base := widget.RichTextStyle{SizeName: theme.SizeNameCaptionText}
	seg := func(s string, style widget.RichTextStyle) []widget.RichTextSegment {
		if s == "" {
			s = "—"
		}
		return []widget.RichTextSegment{&widget.TextSegment{Text: s, Style: style}}
	}
	cellStyle := func(c fyne.ThemeColorName) widget.RichTextStyle {
		s := base
		s.ColorName = c
		return s
	}

	switch col {
	case colHost:
		return seg(st.Name, base)
	case colStatus:
		if st.Healthy {
			return seg("healthy", cellStyle(theme.ColorNameSuccess))
		}
		return seg("down", cellStyle(theme.ColorNameError))
	case colInfo: // hostname when up, error reason when down
		if !st.Healthy {
			return seg(st.Error, cellStyle(theme.ColorNameError))
		}
		return seg(st.Hostname, base)
	}
	return nil
}

// fixedWidth pins the wrapped object to a constant width. Border honors
// MinSize for its left slot, and unlike HSplit there is no divider the user
// can drag. The width must be a constant: deriving it from the window or the
// pane's own size feeds back into layout and the window grows on its own
// (owner click-test, 2026-12-17).
//
// Must be a proper fyne.Widget (BaseWidget + CreateRenderer) — the real GL
// painter's type switch only renders canvas.* types and widgets with
// renderers; a bare CanvasObject wrapper is silently dropped (Fyne v2.8.4,
// internal/painter/gl/draw.go:394).
type fixedWidth struct {
	widget.BaseWidget
	child fyne.CanvasObject
	width float32
}

func newFixedWidth(child fyne.CanvasObject, width float32) *fixedWidth {
	f := &fixedWidth{child: child, width: width}
	f.ExtendBaseWidget(f)
	return f
}

func (f *fixedWidth) CreateRenderer() fyne.WidgetRenderer {
	return &fixedWidthRenderer{obj: f}
}

func (f *fixedWidth) MinSize() fyne.Size {
	return fyne.NewSize(f.width, f.child.MinSize().Height)
}

type fixedWidthRenderer struct {
	obj *fixedWidth
}

func (r *fixedWidthRenderer) Layout(size fyne.Size) {
	r.obj.child.Resize(fyne.NewSize(r.obj.width, size.Height))
	r.obj.child.Move(fyne.NewPos(0, 0))
}

func (r *fixedWidthRenderer) MinSize() fyne.Size {
	return r.obj.MinSize()
}

func (r *fixedWidthRenderer) Refresh() {
	// Refresh the child, not the widget itself — calling obj.Refresh() here
	// causes infinite recursion (the widget's refresh calls the renderer's
	// refresh, which calls the widget's refresh, and so on).
	if c, ok := r.obj.child.(fyne.Widget); ok {
		c.Refresh()
	}
}

func (r *fixedWidthRenderer) Destroy() {
}

func (r *fixedWidthRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.obj.child}
}
