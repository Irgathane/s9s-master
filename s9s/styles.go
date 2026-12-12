package main

import "github.com/charmbracelet/lipgloss"

var (
	accent = lipgloss.Color("#7D56F4")

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FAFAFA")).
			Background(accent)

	footerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#8A8A8A"))

	bodyStyle = lipgloss.NewStyle().
			Foreground(bodyColour)

	tableHeadStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#9E9E9E"))

	markerStyle = lipgloss.NewStyle().Foreground(accent)

	filterStyle = lipgloss.NewStyle().Foreground(accent)

	dimLabelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#7A7A7A"))

	noteStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8A8A8A"))

	boldStyle = lipgloss.NewStyle().Bold(true)

	bannerStyle = lipgloss.NewStyle().Foreground(failColour)

	// Unit states: running is green, failed red, activating yellow,
	// inactive dim. Anything else keeps the normal text colour.
	bodyColour     = lipgloss.Color("#DDDDDD")
	okColour       = lipgloss.Color("#5FD75F")
	failColour     = lipgloss.Color("#FF5F5F")
	warnColour     = lipgloss.Color("#FFD75F")
	inactiveColour = lipgloss.Color("#6C6C6C")
)

// priorityColour colours a log line by syslog priority: 0-3 red, 4 yellow,
// 7 dim, everything else normal.
func priorityColour(priority string) lipgloss.TerminalColor {
	switch priority {
	case "0", "1", "2", "3":
		return failColour
	case "4":
		return warnColour
	case "7":
		return inactiveColour
	}
	return bodyColour
}

// stateColour is the colour of a unit's ACTIVE value.
func stateColour(active string) lipgloss.TerminalColor {
	switch active {
	case "active", "running":
		return okColour
	case "failed":
		return failColour
	case "activating":
		return warnColour
	case "inactive":
		return inactiveColour
	}
	return bodyColour
}
