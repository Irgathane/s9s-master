package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func testModel(t *testing.T, width int) Model {
	t.Helper()
	m := newModel()
	m.loading, m.fetching = false, false
	m.width, m.height = width, 24
	m.services = sampleUnits(t)
	return m
}

func TestCursorStaysOnSameUnit(t *testing.T) {
	m := testModel(t, 100)
	m.cursor = 2
	before := m.services[m.cursor].Unit

	m.keepCursor([]service{
		{Unit: "zzz.service", Active: "active", Sub: "running"},
		m.services[2],
		{Unit: "aaa.service", Active: "active", Sub: "running"},
	})

	if got := m.services[m.cursor].Unit; got != before {
		t.Errorf("cursor moved to %q, want %q", got, before)
	}
}

func TestCursorSurvivesUnitDisappearing(t *testing.T) {
	m := testModel(t, 100)
	m.cursor = 3
	m.keepCursor([]service{{Unit: "only.service"}})
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0", m.cursor)
	}
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	m := testModel(t, 100)
	m.height = 10 // 7 rows visible
	for i := 0; i < 30; i++ {
		m.services = append(m.services, service{Unit: "u.service", Active: "active"})
	}

	m.moveCursorTo(len(m.services) - 1)
	if m.cursor < m.offset || m.cursor >= m.offset+m.tableRows() {
		t.Errorf("cursor %d outside window [%d,%d)", m.cursor, m.offset, m.offset+m.tableRows())
	}

	m.moveCursorTo(0)
	if m.offset != 0 {
		t.Errorf("offset = %d at the top, want 0", m.offset)
	}
}

func TestCursorStaysInsideList(t *testing.T) {
	m := testModel(t, 100)
	m.moveCursor(-1)
	if m.cursor != 0 {
		t.Errorf("cursor = %d after moving up from the top", m.cursor)
	}
	m.moveCursorTo(999)
	if m.cursor != len(m.services)-1 {
		t.Errorf("cursor = %d, want %d", m.cursor, len(m.services)-1)
	}
}

func TestVisibleMatchesNameAndDescription(t *testing.T) {
	m := testModel(t, 100)

	m.filter = "CUPS" // uppercase filter, lowercase data
	if got := m.visible(); len(got) != 1 || got[0].Unit != "cups.service" {
		t.Errorf("name filter = %v, want cups.service", got)
	}

	m.filter = "apt download" // description only
	if got := m.visible(); len(got) != 1 || got[0].Unit != "apt-daily.service" {
		t.Errorf("description filter = %v, want apt-daily.service", got)
	}

	m.filter = "nothing-matches-this"
	if got := m.visible(); len(got) != 0 {
		t.Errorf("filter matched %v, want nothing", got)
	}
}

func TestFilterKeepsSelectionWhileVisible(t *testing.T) {
	m := testModel(t, 100)
	m.cursor = 1 // cups.service

	m.applyFilter("cups")
	if got := m.selectedUnit(); got != "cups.service" {
		t.Errorf("selected %q, want cups.service", got)
	}
}

func TestFilterMovesCursorWhenSelectionDrops(t *testing.T) {
	m := testModel(t, 100)
	m.cursor = 3 // auditd.service

	m.applyFilter("cups")
	if got := m.selectedUnit(); got != "cups.service" {
		t.Errorf("selected %q, want the first match", got)
	}
}

func TestTypingDoesNotNavigateWhileFiltering(t *testing.T) {
	for _, r := range []rune{'j', 'k', 'g', 'G', 'f', 'q'} {
		m := testModel(t, 100)
		m.startFilter()
		before := m.cursor

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		got := updated.(Model)

		if got.cursor != before {
			t.Errorf("%q moved the cursor from %d to %d", r, before, got.cursor)
		}
		if got.input.Value() != string(r) {
			t.Errorf("%q was not typed into the filter: %q", r, got.input.Value())
		}
		if !got.filtering {
			t.Errorf("%q left the filter", r)
		}
	}
}

func TestEscClearsAndUnfocuses(t *testing.T) {
	m := testModel(t, 100)
	m.startFilter()
	m.applyFilter("cups")

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	got := updated.(Model)

	if got.filtering || got.filter != "" {
		t.Errorf("esc left filtering=%v filter=%q", got.filtering, got.filter)
	}
	if len(got.visible()) != len(got.services) {
		t.Errorf("esc kept the list filtered: %d of %d", len(got.visible()), len(got.services))
	}
}

func TestEscClearsAppliedFilterFromList(t *testing.T) {
	m := testModel(t, 100)
	m.applyFilter("cups") // applied, but the input is closed

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	got := updated.(Model)

	if got.filter != "" {
		t.Errorf("esc left the filter as %q", got.filter)
	}
	if len(got.visible()) != len(got.services) {
		t.Errorf("esc kept the list filtered")
	}
}

func TestEnterKeepsFilter(t *testing.T) {
	m := testModel(t, 100)
	m.startFilter()
	m.applyFilter("cups")

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(Model)

	if got.filtering {
		t.Error("enter left the input focused")
	}
	if got.filter != "cups" {
		t.Errorf("enter changed the filter to %q", got.filter)
	}
}

func TestFilterSurvivesRefresh(t *testing.T) {
	m := testModel(t, 100)
	m.applyFilter("apt")
	before, beforeCount := m.selectedUnit(), len(m.visible())

	m.keepCursor(sampleUnits(t))
	if got := m.selectedUnit(); got != before {
		t.Errorf("refresh moved the selection from %q to %q", before, got)
	}
	if got := len(m.visible()); got != beforeCount {
		t.Errorf("refresh changed the match count from %d to %d", beforeCount, got)
	}
	if m.filter != "apt" {
		t.Errorf("refresh dropped the filter: %q", m.filter)
	}
}

func TestFilterSurvivesUnitDisappearing(t *testing.T) {
	m := testModel(t, 100)
	m.applyFilter("cups")

	m.keepCursor([]service{{Unit: "cron.service", Active: "active", Sub: "running"}})
	if m.cursor != 0 {
		t.Errorf("cursor = %d with no matches, want 0", m.cursor)
	}
	m.applyFilter("")
	if m.selectedUnit() != "cron.service" {
		t.Errorf("selected %q after clearing", m.selectedUnit())
	}
}

func TestEnterOpensUnitView(t *testing.T) {
	m := testModel(t, 100)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(Model)

	if !got.showUnit {
		t.Fatal("enter did not open the unit view")
	}
	if got.pane.name != "cron.service" || !got.pane.loading {
		t.Errorf("pane = %+v, want a loading cron.service", got.pane)
	}
	if cmd == nil {
		t.Error("enter returned no fetch command")
	}
}

func TestEscClosesUnitView(t *testing.T) {
	m := unitModel(t, 100, 30)
	m.pane.loading = false

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	got := updated.(Model)

	if got.showUnit {
		t.Error("esc did not close the unit view")
	}
	if got.pane.name != "" {
		t.Errorf("pane kept %q after closing", got.pane.name)
	}
}

func TestUnitKeysScroll(t *testing.T) {
	m := unitModel(t, 40, 14) // narrow, so the file wraps into many lines
	m.pane.loading = false

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	if m.pane.scroll != 1 {
		t.Errorf("scroll = %d after j, want 1", m.pane.scroll)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	m = updated.(Model)
	if m.pane.scroll != m.maxUnitScroll() {
		t.Errorf("scroll = %d after G, want %d", m.pane.scroll, m.maxUnitScroll())
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = updated.(Model)
	if m.pane.scroll != 0 {
		t.Errorf("scroll = %d after g, want 0", m.pane.scroll)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(Model)
	if m.pane.scroll != 0 {
		t.Errorf("scroll = %d above the top, want 0", m.pane.scroll)
	}
}

func TestStaleUnitResultIsIgnored(t *testing.T) {
	m := testModel(t, 100)
	updated, _ := m.Update(unitMsg{name: "cron.service", info: unitInfo{Description: "late"}})
	if got := updated.(Model); got.showUnit || got.pane.name != "" {
		t.Errorf("a closed view accepted a unit result: %+v", got.pane)
	}
}

func TestUnitResultFillsThePane(t *testing.T) {
	m := unitModel(t, 100, 30)
	m.pane = unitPane{name: "cron.service", loading: true}

	updated, _ := m.Update(unitMsg{name: "cron.service", info: unitInfo{Description: "x", File: "[Unit]\n"}})
	got := updated.(Model)

	if got.pane.loading || got.pane.info.Description != "x" {
		t.Errorf("pane = %+v", got.pane)
	}
}

func TestEmptyListIsSafe(t *testing.T) {
	m := testModel(t, 100)
	m.services = nil
	m.moveCursor(1)
	m.clampScroll()
	if m.cursor != 0 || m.offset != 0 {
		t.Errorf("cursor=%d offset=%d on an empty list", m.cursor, m.offset)
	}
}
