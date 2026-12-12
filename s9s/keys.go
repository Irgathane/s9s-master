package main

import "github.com/charmbracelet/bubbles/key"

// keyMap holds every binding the app responds to. The footer help is generated
// from it, so a key cannot show up in one place and not the other.
type keyMap struct {
	Quit     key.Binding
	Up       key.Binding
	Down     key.Binding
	Top      key.Binding
	Bottom   key.Binding
	PageUp   key.Binding
	PageDown key.Binding
	Filter   key.Binding
	Clear    key.Binding
	Open     key.Binding
	Back     key.Binding
	Logs     key.Binding
	Follow   key.Binding
	Restart  key.Binding
}

var keys = keyMap{
	Quit:     key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	Up:       key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
	Down:     key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
	Top:      key.NewBinding(key.WithKeys("g"), key.WithHelp("g/G", "ends")),
	Bottom:   key.NewBinding(key.WithKeys("G"), key.WithHelp("g/G", "ends")),
	PageUp:   key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup/pgdn", "page")),
	PageDown: key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgup/pgdn", "page")),
	Filter:   key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
	Clear:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear")),
	Open:     key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "unit file")),
	Back:     key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
	Logs:     key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "logs")),
	Follow:   key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "follow")),
	Restart:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restart log")),
}

// footerHints is the footer's key list. "esc clear filter" only appears while a
// filter is applied; the list is ordered so that dropping hints for a narrow
// terminal sacrifices navigation before the filter, and never quit.
func (m Model) footerHints() []key.Binding {
	hints := []key.Binding{m.keys.Filter}
	if m.filter != "" {
		hints = append(hints, m.keys.Clear)
	}
	hints = append(hints, m.keys.Open, m.keys.Logs, m.keys.Up, m.keys.Down,
		m.keys.Top, m.keys.PageUp, m.keys.Quit)
	return hints
}

// logHints is the footer inside the live log view.
func (m Model) logHints() []key.Binding {
	return []key.Binding{m.keys.Back, m.keys.Follow, m.keys.Restart, m.keys.Up,
		m.keys.Down, m.keys.Top, m.keys.PageUp, m.keys.Quit}
}

// unitHints is the footer inside the unit file view. "esc back" comes first so
// a narrow terminal drops scrolling hints before the only way out.
func (m Model) unitHints() []key.Binding {
	return []key.Binding{m.keys.Back, m.keys.Up, m.keys.Down, m.keys.Top,
		m.keys.PageUp, m.keys.Quit}
}
