package main

import "fmt"

// formatUptime renders a duration in seconds as the two most significant
// units, e.g. "5d 3h", "3h 24m", "17m", "42s".
func formatUptime(seconds int64) string {
	if seconds <= 0 {
		return "—"
	}
	d := seconds / 86400
	seconds %= 86400
	h := seconds / 3600
	seconds %= 3600
	m := seconds / 60
	s := seconds % 60

	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh", d, h)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}
