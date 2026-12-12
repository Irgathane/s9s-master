package main

import (
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// Model is the whole application state. Everything the UI draws comes from it.
type Model struct {
	width  int
	height int
	help   help.Model
	keys   keyMap

	services []service
	loading  bool // no successful fetch yet
	fetching bool // a systemctl call is in flight
	err      error

	filter    string // filter text that is applied to the list
	filtering bool   // the filter input has the keyboard
	input     textinput.Model

	cursor int // index into the visible (filtered) rows
	offset int // index of the first visible row

	showUnit bool     // the unit file view is on screen
	pane     unitPane // what the unit file view shows

	showLogs bool    // the live log view is on screen
	log      logPane // what the live log view shows
}

// logPane is the state of the live log view.
type logPane struct {
	name   string
	stream *logStream
	lines  []logLine
	scroll int // first visible line, used only when follow is off
	follow bool
	ended  bool
	err    error
	reason string // journalctl's own last words, when it stopped on its own
	hint   string // what the user can do about a permission failure
}

// unitPane is the state of the unit file view.
type unitPane struct {
	name    string
	info    unitInfo
	err     error
	loading bool
	scroll  int // first visible line of the unit file
}

func newModel() Model {
	return Model{
		help:     help.New(),
		keys:     keys,
		input:    newFilterInput(),
		loading:  true,
		fetching: true,
	}
}

func newFilterInput() textinput.Model {
	ti := textinput.New()
	ti.Prompt = "" // the footer draws the "/" itself
	ti.CharLimit = 80
	return ti
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(fetchServices(), refreshTick())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clampScroll()
		return m, nil

	case servicesMsg:
		m.fetching = false
		m.loading = false
		if msg.err != nil {
			m.err = msg.err // keep showing the rows we already have
			return m, nil
		}
		m.err = nil
		m.keepCursor(msg.services)
		return m, nil

	case refreshTickMsg:
		if m.fetching {
			return m, refreshTick() // last fetch is still running
		}
		m.fetching = true
		return m, tea.Batch(fetchServices(), refreshTick())

	case unitMsg:
		if !m.showUnit || msg.name != m.pane.name {
			return m, nil // the view was closed before this arrived
		}
		m.pane.loading = false
		m.pane.info = msg.info
		m.pane.err = msg.err
		m.pane.scroll = 0
		return m, nil

	case logsStartedMsg:
		if !m.showLogs || msg.unit != m.log.name {
			if msg.stream != nil {
				msg.stream.close() // the view closed while this was starting
			}
			return m, nil
		}
		if msg.err != nil {
			m.log.err = msg.err
			return m, nil
		}
		m.log.stream = msg.stream
		return m, waitForLogs(msg.stream)

	case logLineMsg:
		if msg.stream != m.log.stream {
			return m, nil // stale line from a stream we already closed
		}
		m.appendLog(msg.line)
		return m, waitForLogs(msg.stream)

	case logEndedMsg:
		if msg.stream != m.log.stream {
			return m, nil
		}
		m.log.stream = nil
		m.log.ended = true
		m.log.reason = msg.reason
		m.log.hint = permissionHint(msg.reason)
		return m, nil

	case tea.KeyMsg:
		if m.filtering {
			return m.filterKeys(msg)
		}
		if m.showUnit {
			return m.unitKeys(msg)
		}
		if m.showLogs {
			return m.logKeys(msg)
		}
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, m.quit()
		case key.Matches(msg, m.keys.Filter):
			return m, m.startFilter()
		case key.Matches(msg, m.keys.Clear):
			if m.filter != "" {
				m.applyFilter("")
				m.input.SetValue("")
			}
		case key.Matches(msg, m.keys.Up):
			m.moveCursor(-1)
		case key.Matches(msg, m.keys.Down):
			m.moveCursor(1)
		case key.Matches(msg, m.keys.Top):
			m.moveCursorTo(0)
		case key.Matches(msg, m.keys.Bottom):
			m.moveCursorTo(len(m.visible()) - 1)
		case key.Matches(msg, m.keys.PageUp):
			m.moveCursor(-m.tableRows())
		case key.Matches(msg, m.keys.PageDown):
			m.moveCursor(m.tableRows())
		case key.Matches(msg, m.keys.Open):
			return m, m.openUnit()
		case key.Matches(msg, m.keys.Logs):
			return m, m.openLogs()
		}
		return m, nil
	}
	return m, nil
}

// filterKeys gives every keystroke to the input. Navigation and quit letters
// included: typing "q", "j", "g" or "G" must type, not act.
func (m Model) filterKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.stopFilter(true)
		return m, nil
	case "enter":
		m.stopFilter(false)
		return m, nil
	case "ctrl+c":
		return m, m.quit()
	}

	before := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if after := m.input.Value(); after != before {
		m.applyFilter(after)
	}
	return m, cmd
}

// logKeys scrolls the live log; esc stops the stream and goes back.
func (m Model) logKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, m.quit()
	case key.Matches(msg, m.keys.Back):
		m.closeLogs()
	case key.Matches(msg, m.keys.Follow):
		m.log.follow = true
	case key.Matches(msg, m.keys.Bottom):
		m.log.follow = true
	case key.Matches(msg, m.keys.Top):
		m.log.follow = false
		m.log.scroll = 0
	case key.Matches(msg, m.keys.Up):
		m.scrollLogs(-1)
	case key.Matches(msg, m.keys.Down):
		m.scrollLogs(1)
	case key.Matches(msg, m.keys.PageUp):
		m.scrollLogs(-m.logRows())
	case key.Matches(msg, m.keys.PageDown):
		m.scrollLogs(m.logRows())
	case key.Matches(msg, m.keys.Restart):
		return m, m.restartLogs()
	}
	return m, nil
}

func (m *Model) openLogs() tea.Cmd {
	name := m.selectedUnit()
	if name == "" {
		return nil
	}
	m.closeLogs()
	m.showLogs = true
	m.log = logPane{name: name, follow: true}
	return startLogs(name)
}

// closeLogs kills the stream so no journalctl outlives the view.
func (m *Model) closeLogs() {
	if m.log.stream != nil {
		m.log.stream.close()
	}
	m.showLogs = false
	m.log = logPane{}
}

func (m *Model) restartLogs() tea.Cmd {
	if m.log.name == "" {
		return nil
	}
	if m.log.stream != nil {
		m.log.stream.close()
	}
	name := m.log.name
	m.log = logPane{name: name, follow: true}
	return startLogs(name)
}

// quit stops the stream before leaving, so nothing is left running.
func (m *Model) quit() tea.Cmd {
	m.closeLogs()
	return tea.Quit
}

func (m *Model) appendLog(line logLine) {
	m.log.lines = append(m.log.lines, line)
	if over := len(m.log.lines) - logBufferMax; over > 0 {
		drop := min(over+500, len(m.log.lines))
		m.log.lines = m.log.lines[drop:]
		m.log.scroll = max(m.log.scroll-drop, 0)
	}
}

// scrollLogs moves the viewport and pauses follow. Scrolling back to the bottom
// resumes it, like tail.
func (m *Model) scrollLogs(delta int) {
	rows := m.logRows()
	bottom := max(len(m.log.lines)-rows, 0)

	if m.log.follow {
		if delta >= 0 {
			return // already showing the newest line
		}
		m.log.follow = false
		m.log.scroll = bottom
	}
	m.log.scroll = min(max(m.log.scroll+delta, 0), bottom)
	if m.log.scroll == bottom {
		m.log.follow = true
	}
}

// logRows is how many log lines fit between header, banners and footer.
func (m Model) logRows() int {
	return max(m.height-2-len(m.logBanners()), 0)
}

// unitKeys scrolls the unit file view; esc goes back to the list.
func (m Model) unitKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, m.quit()
	case key.Matches(msg, m.keys.Back):
		m.showUnit = false
		m.pane = unitPane{}
	case key.Matches(msg, m.keys.Up):
		m.scrollUnit(-1)
	case key.Matches(msg, m.keys.Down):
		m.scrollUnit(1)
	case key.Matches(msg, m.keys.Top):
		m.scrollUnit(-len(m.unitLines()))
	case key.Matches(msg, m.keys.Bottom):
		m.scrollUnit(len(m.unitLines()))
	case key.Matches(msg, m.keys.PageUp):
		m.scrollUnit(-m.unitFileRows())
	case key.Matches(msg, m.keys.PageDown):
		m.scrollUnit(m.unitFileRows())
	}
	return m, nil
}

func (m *Model) openUnit() tea.Cmd {
	name := m.selectedUnit()
	if name == "" {
		return nil
	}
	m.showUnit = true
	m.pane = unitPane{name: name, loading: true}
	return fetchUnit(name)
}

func (m *Model) scrollUnit(delta int) {
	m.pane.scroll = min(max(m.pane.scroll+delta, 0), m.maxUnitScroll())
}

func (m Model) maxUnitScroll() int {
	return max(len(m.unitLines())-m.unitFileRows(), 0)
}

// unitFileRows is how many lines of the unit file fit under the properties.
func (m Model) unitFileRows() int {
	return max(m.height-2-len(unitPropertyLabels)-1, 0) // header/footer, properties, blank line
}

// unitLines is the unit file, wrapped to the terminal so nothing is cut off.
func (m Model) unitLines() []string {
	if m.pane.info.FileErr != nil || m.pane.info.File == "" {
		return nil
	}
	return wrapText(m.pane.info.File, m.width)
}

func (m Model) View() string {
	return m.layout()
}

// startFilter opens the input with the current filter text, ready to edit.
func (m *Model) startFilter() tea.Cmd {
	m.filtering = true
	m.input.SetValue(m.filter)
	m.input.CursorEnd()
	return m.input.Focus()
}

func (m *Model) stopFilter(clear bool) {
	m.filtering = false
	m.input.Blur()
	if clear {
		m.input.SetValue("")
		m.applyFilter("")
	}
}

// applyFilter narrows the list, keeping the cursor on the same unit when that
// unit is still visible.
func (m *Model) applyFilter(text string) {
	was := m.selectedUnit()
	m.filter = text
	m.selectUnit(was, 0)
}

// visible is the list the user sees: every service, or those whose name or
// description contains the filter text, ignoring case.
func (m Model) visible() []service {
	if m.filter == "" {
		return m.services
	}
	needle := strings.ToLower(m.filter)
	var out []service
	for _, s := range m.services {
		if strings.Contains(strings.ToLower(s.Unit), needle) ||
			strings.Contains(strings.ToLower(s.Description), needle) {
			out = append(out, s)
		}
	}
	return out
}

func (m Model) selectedUnit() string {
	vis := m.visible()
	if m.cursor < 0 || m.cursor >= len(vis) {
		return ""
	}
	return vis[m.cursor].Unit
}

// keepCursor swaps in a fresh list but leaves the cursor on the same unit, so
// the twice-a-second refresh never moves the selection.
func (m *Model) keepCursor(list []service) {
	was, wasIndex := m.selectedUnit(), m.cursor
	m.services = list
	m.selectUnit(was, wasIndex)
}

func (m *Model) selectUnit(unit string, fallback int) {
	vis := m.visible()
	if len(vis) == 0 {
		m.cursor, m.offset = 0, 0
		return
	}
	m.cursor = min(fallback, len(vis)-1)
	for i, s := range vis {
		if s.Unit == unit {
			m.cursor = i
			break
		}
	}
	m.clampScroll()
}

func (m *Model) moveCursor(delta int) {
	m.cursor += delta
	m.clampScroll()
}

func (m *Model) moveCursorTo(index int) {
	m.cursor = index
	m.clampScroll()
}

// clampScroll keeps the cursor inside the visible rows and the viewport
// around the cursor.
func (m *Model) clampScroll() {
	vis := m.visible()
	if len(vis) == 0 {
		m.cursor, m.offset = 0, 0
		return
	}
	m.cursor = min(max(m.cursor, 0), len(vis)-1)

	rows := m.tableRows()
	if rows <= 0 {
		m.offset = 0
		return
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	m.offset = min(max(m.offset, 0), max(len(vis)-rows, 0))
}

// tableRows is how many service rows fit on screen.
func (m Model) tableRows() int {
	if m.loading {
		return 0
	}
	rows := m.height - 3 // header, table heading, footer
	if m.err != nil {
		rows-- // the error banner takes one row
	}
	return max(rows, 0)
}
