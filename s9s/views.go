package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
)

// unitPropertyLabels is the properties block, in the order the spec lists it.
var unitPropertyLabels = []string{
	"Description", "LoadState", "ActiveState", "SubState", "MainPID", "FragmentPath",
}

// layout stacks header, body and footer into exactly the terminal height.
func (m Model) layout() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	header := m.renderHeader()
	footer := m.renderFooter()

	body := m.renderBody()
	switch {
	case m.showUnit:
		body = m.renderUnit()
	case m.showLogs:
		body = m.renderLogs()
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		fitHeight(body, m.height-lipgloss.Height(header)-lipgloss.Height(footer)),
		footer,
	)
}

func (m Model) renderHeader() string {
	if m.showUnit {
		return headerStyle.Width(m.width).Render(clip(" s9s · unit file · "+m.pane.name, m.width))
	}
	if m.showLogs {
		state := ""
		switch {
		case m.log.ended:
			state = " · ended"
		case !m.log.follow:
			state = " · paused"
		}
		return headerStyle.Width(m.width).Render(clip(" s9s · logs · "+m.log.name+state, m.width))
	}
	line := " s9s · loading services…"
	if !m.loading {
		running, failed := 0, 0
		for _, s := range m.services {
			if s.Sub == "running" {
				running++
			}
			if s.Active == "failed" {
				failed++
			}
		}
		line = fmt.Sprintf(" s9s · %d services · %d running · %d failed",
			len(m.services), running, failed)
	}
	return headerStyle.Width(m.width).Render(clip(line, m.width))
}

func (m Model) renderBody() string {
	height := m.height - 2
	var parts []string

	if m.err != nil {
		parts = append(parts, bannerStyle.Render(clip(" "+m.err.Error(), m.width)))
		height--
	}

	vis := m.visible()
	switch {
	case m.loading:
		parts = append(parts, m.centered(height, "loading services…"))
	case len(vis) == 0 && m.filter != "":
		parts = append(parts, m.centered(height, "no services match "+m.filter))
	case len(vis) == 0:
		parts = append(parts, m.centered(height, "no services found"))
	default:
		parts = append(parts, m.renderTable(vis, height))
	}
	return strings.Join(parts, "\n")
}

func (m Model) renderTable(vis []service, height int) string {
	if height <= 0 {
		return ""
	}
	widths := m.columnWidths(vis)

	head := [5]string{"NAME", "LOAD", "ACTIVE", "SUB", "DESCRIPTION"}
	for i := range head {
		head[i] = pad(head[i], widths[i])
	}
	lines := []string{tableHeadStyle.Render(m.rowLine(" ", head, widths))}

	for i := 0; i < height-1; i++ {
		idx := m.offset + i
		if idx >= len(vis) {
			break
		}
		lines = append(lines, m.serviceLine(vis, widths, idx))
	}
	return strings.Join(lines, "\n")
}

func (m Model) serviceLine(vis []service, widths [5]int, idx int) string {
	s := vis[idx]
	selected := idx == m.cursor

	marker := " "
	if selected {
		marker = markerStyle.Render("▌")
	}
	cells := [5]string{
		pad(s.Unit, widths[0]),
		pad(s.Load, widths[1]),
		pad(s.Active, widths[2]),
		pad(s.Sub, widths[3]),
		pad(s.Description, widths[4]),
	}
	if selected {
		cells[0] = boldStyle.Render(cells[0])
	}
	cells[2] = lipgloss.NewStyle().Foreground(stateColour(s.Active)).Render(cells[2])

	return m.rowLine(marker, cells, widths)
}

// rowLine joins already-padded cells into one line of exactly the terminal
// width. Columns with width 0 are hidden.
func (m Model) rowLine(marker string, cells [5]string, widths [5]int) string {
	var b strings.Builder
	b.WriteString(marker)
	b.WriteString(" ")

	first := true
	for i, w := range widths {
		if w <= 0 {
			continue
		}
		if !first {
			b.WriteString("  ")
		}
		b.WriteString(cells[i])
		first = false
	}

	line := b.String()
	if fill := m.width - lipgloss.Width(line); fill > 0 {
		line += strings.Repeat(" ", fill)
	}
	return line
}

// columnWidths gives every cell its width for the current terminal. Columns
// that cannot fit are hidden in order of usefulness (LOAD, then SUB, then
// ACTIVE) so a narrow terminal loses detail instead of wrapping.
func (m Model) columnWidths(vis []service) [5]int {
	var w [5]int
	for i, heading := range [5]string{"NAME", "LOAD", "ACTIVE", "SUB", "DESCRIPTION"} {
		w[i] = lipgloss.Width(heading)
	}
	for _, s := range vis {
		for i, cell := range [5]string{s.Unit, s.Load, s.Active, s.Sub, s.Description} {
			w[i] = max(w[i], lipgloss.Width(cell))
		}
	}

	w[0] = min(w[0], 34)
	w[0] = min(w[0], max(12, m.width/3))
	w[0] = min(w[0], max(4, m.width-2)) // the marker and its space come first
	w[1] = min(w[1], 9)
	w[2] = min(w[2], 11)
	w[3] = min(w[3], 12)
	w[4] = 0

	for _, hide := range []int{0, 1, 3, 2} {
		if hide > 0 {
			w[hide] = 0
		}
		used, count := 2, 0 // cursor marker and the space after it
		for i := 0; i < 4; i++ {
			if w[i] > 0 {
				used += w[i]
				count++
			}
		}
		if count > 1 {
			used += 2 * (count - 1)
		}
		if room := m.width - used - 2; room >= 10 {
			w[4] = room
			return w
		}
	}
	return w
}

func (m Model) centered(height int, text string) string {
	if height <= 0 {
		return ""
	}
	return bodyStyle.
		Width(m.width).
		Height(height).
		Align(lipgloss.Center, lipgloss.Center).
		Render(clip(text, m.width))
}

func (m Model) renderFooter() string {
	switch {
	case m.filtering:
		return m.filterFooter()
	case m.showUnit:
		return m.hintFooter("", m.unitHints())
	case m.showLogs:
		return m.hintFooter("", m.logHints())
	}

	label := ""
	if m.filter != "" {
		label = filterStyle.Render("/"+clip(m.filter, max(8, m.width/4))) + "  "
	}
	return m.hintFooter(label, m.footerHints())
}

// hintFooter lays hints out on one line, dropping the least important ones
// instead of wrapping or cutting a hint in half.
func (m Model) hintFooter(label string, hints []key.Binding) string {
	for {
		left := " " + label + m.help.ShortHelpView(hints)
		if lipgloss.Width(left) <= m.width {
			return footerStyle.Render(m.fillWidth(left))
		}
		if len(hints) <= 1 {
			break
		}
		hints = append(hints[:len(hints)-2:len(hints)-2], hints[len(hints)-1])
	}
	// Too narrow even for the quit hint: show the filter text if there is one.
	return footerStyle.Render(m.fillWidth(clip(" "+label, m.width)))
}

// fillWidth pads s with spaces to exactly the terminal width.
func (m Model) fillWidth(s string) string {
	if fill := m.width - lipgloss.Width(s); fill > 0 {
		return s + strings.Repeat(" ", fill)
	}
	return s
}

// renderUnit is the unit file view: properties, a blank line, then the file
// itself, scrolled by m.pane.scroll.
func (m Model) renderUnit() string {
	height := m.height - 2

	// A hard failure (systemctl missing, timeout) replaces the whole view: the
	// properties would only be dashes.
	if m.pane.err != nil {
		return bannerStyle.Render(m.fillWidth(clip(" "+m.pane.err.Error(), m.width)))
	}

	if m.pane.loading {
		return m.centered(height, "loading "+m.pane.name+"…")
	}

	info := m.pane.info
	values := []string{info.Description, info.LoadState, info.ActiveState,
		info.SubState, info.MainPID, info.FragmentPath}
	parts := make([]string, 0, len(values)+2)
	for i, label := range unitPropertyLabels {
		parts = append(parts, m.propertyLine(label, values[i]))
	}
	parts = append(parts, "")
	parts = append(parts, m.renderUnitFile())

	return strings.Join(parts, "\n")
}

// renderLogs is the live log view: banners, then the newest lines (or the
// scrolled window when follow is paused).
func (m Model) renderLogs() string {
	banners := m.logBanners()
	parts := append([]string{}, banners...)
	parts = append(parts, m.renderLogLines(max(m.height-2-len(banners), 0)))
	return strings.Join(parts, "\n")
}

// logBanners is everything above the log lines. renderLogs and logRows both use
// it, so a banner can never steal a row from the layout by accident.
func (m Model) logBanners() []string {
	var out []string
	if m.log.err != nil {
		out = append(out, bannerStyle.Render(
			m.fillWidth(clip(" "+m.log.err.Error(), m.width))))
	}
	if !m.log.ended {
		return out
	}
	out = append(out, noteStyle.Render(
		m.fillWidth(clip(" log stream ended — press r to restart it", m.width))))
	if m.log.reason != "" {
		out = append(out, noteStyle.Render(m.fillWidth(clip("   "+m.log.reason, m.width))))
	}
	if m.log.hint != "" {
		out = append(out, noteStyle.Render(m.fillWidth(clip("   "+m.log.hint, m.width))))
	}
	return out
}

func (m Model) renderLogLines(height int) string {
	if height <= 0 {
		return ""
	}
	if len(m.log.lines) == 0 {
		return m.centered(height, "waiting for log lines…")
	}

	start, end := m.logWindow(height)
	out := make([]string, 0, height)
	for i := start; i < end; i++ {
		out = append(out, m.logLineText(m.log.lines[i]))
	}
	return strings.Join(out, "\n")
}

// logWindow is the slice of lines on screen: the newest ones while following,
// the scrolled window otherwise.
func (m Model) logWindow(rows int) (int, int) {
	n := len(m.log.lines)
	if rows <= 0 || n == 0 {
		return 0, 0
	}
	bottom := max(n-rows, 0)
	if m.log.follow {
		return bottom, n
	}
	start := min(max(m.log.scroll, 0), bottom)
	return start, min(start+rows, n)
}

func (m Model) logLineText(l logLine) string {
	stamp := "??:??:??"
	if l.hasTime {
		stamp = l.when.Format("15:04:05")
	}
	text := stamp + " " + strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7F {
			return ' ' // a newline inside a message must not break the layout
		}
		return r
	}, l.message)
	return lipgloss.NewStyle().Foreground(priorityColour(l.priority)).Render(pad(text, m.width))
}

func (m Model) propertyLine(label, value string) string {
	if value == "" {
		value = "—"
	}
	valueWidth := m.width - 16
	if valueWidth < 1 {
		return m.fillWidth(clip(" "+label+" "+value, m.width))
	}
	return " " + dimLabelStyle.Render(pad(label, 14)) + " " + pad(value, valueWidth)
}

func (m Model) renderUnitFile() string {
	rows := m.unitFileRows()
	if rows <= 0 {
		return ""
	}
	if m.pane.info.FileErr != nil {
		return m.centered(rows, m.pane.info.FileErr.Error())
	}
	lines := m.unitLines()
	if len(lines) == 0 {
		return m.centered(rows, "no unit file")
	}

	out := make([]string, 0, rows)
	for i := 0; i < rows; i++ {
		idx := m.pane.scroll + i
		if idx >= len(lines) {
			break
		}
		out = append(out, clip(lines[idx], m.width))
	}
	return strings.Join(out, "\n")
}

// wrapText wraps text to width columns, so a long ExecStart= line stays
// readable instead of being cut off.
func wrapText(text string, width int) []string {
	text = strings.TrimRight(text, "\n")
	if width <= 0 || text == "" {
		return nil
	}
	return strings.Split(lipgloss.NewStyle().Width(width).Render(text), "\n")
}

// filterFooter is the bottom line while the filter input has the keyboard: the
// typed text and the two keys that leave the input.
func (m Model) filterFooter() string {
	hint := "enter apply · esc clear "
	for _, h := range []string{hint, ""} {
		m.input.Width = max(8, m.width-lipgloss.Width(h)-4)
		left := " /" + m.input.View()
		if lipgloss.Width(left)+lipgloss.Width(h) <= m.width {
			fill := m.width - lipgloss.Width(left) - lipgloss.Width(h)
			return footerStyle.Render(left + strings.Repeat(" ", fill) + h)
		}
	}
	m.input.Width = 8
	return footerStyle.Render(clip(" /"+m.input.Value(), m.width))
}

// pad cuts or extends s to exactly w cells. Text that does not fit ends in an
// ellipsis; whole runes are trimmed, so a UTF-8 description is never cut in
// half.
func pad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) > w {
		r := []rune(s)
		for len(r) > 0 && lipgloss.Width(string(r)) > w-1 {
			r = r[:len(r)-1]
		}
		s = string(r) + "…"
	}
	if n := lipgloss.Width(s); n < w {
		s += strings.Repeat(" ", w-n)
	}
	return s
}

// clip cuts s down to at most w cells, so a narrow terminal cannot wrap a line
// that must stay a single row.
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	if len(r) > w {
		r = r[:w]
	}
	return string(r)
}

// fitHeight makes s exactly h lines: short content is padded, long content is
// cut at a line boundary so a styled line is never split in the middle.
func fitHeight(s string, h int) string {
	if h <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
