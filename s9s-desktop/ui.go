package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// hostColumns are the table columns, in order.
var hostColumns = []string{"Host", "Status", "Hostname", "OS", "Uptime", "Agent"}

// hostColumnWidths mirror hostColumns.
var hostColumnWidths = []float32{150, 110, 190, 180, 100, 90}

const (
	colHost     = 0
	colStatus   = 1
	colHostname = 2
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

	v.table = widget.NewTable(
		func() (int, int) {
			return len(v.rows) + 1, len(hostColumns) // row 0 is the header
		},
		func() fyne.CanvasObject { return widget.NewRichText() },
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			cell := obj.(*widget.RichText)
			cell.Scroll = fyne.ScrollNone
			if id.Row == 0 {
				cell.Segments = headerSegments(hostColumns[id.Col])
				return
			}
			cell.Segments = v.hostSegments(v.rows[id.Row-1], id.Col)
		},
	)
	v.table.OnSelected = func(id widget.TableCellID) {
		if id.Row == 0 || v.onHostSelect == nil {
			return
		}
		v.onHostSelect(v.rows[id.Row-1].Name)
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

func headerSegments(text string) []widget.RichTextSegment {
	return []widget.RichTextSegment{
		&widget.TextSegment{
			Text:  text,
			Style: widget.RichTextStyle{TextStyle: fyne.TextStyle{Bold: true}, SizeName: theme.SizeNameCaptionText},
		},
	}
}

// hostSegments renders one cell of a host row. An unhealthy host shows its
// error text in the Hostname column so the reason stays visible without a
// tooltip; healthy rows show the real hostname.
func (v *hostsView) hostSegments(st HostStatus, col int) []widget.RichTextSegment {
	base := widget.RichTextStyle{SizeName: theme.SizeNameCaptionText}
	dash := func() []widget.RichTextSegment {
		return []widget.RichTextSegment{&widget.TextSegment{Text: "—", Style: base}}
	}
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
	case colHostname:
		if !st.Healthy {
			return seg(st.Error, cellStyle(theme.ColorNameError))
		}
		return seg(st.Hostname, base)
	case 3:
		return seg(st.OS, base)
	case 4:
		if !st.Healthy || st.UptimeSeconds <= 0 {
			return dash()
		}
		return seg(formatUptime(st.UptimeSeconds), base)
	case 5:
		return seg(st.AgentVersion, base)
	}
	return nil
}
