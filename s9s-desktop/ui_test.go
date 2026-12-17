package main

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// waitRefresh waits for the concurrent host check to land on the UI thread.
func waitRefresh(t *testing.T, v *hostsView) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for v.checking && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if v.checking {
		t.Fatal("refresh never finished")
	}
}

func segmentText(segs []widget.RichTextSegment) string {
	var b strings.Builder
	for _, s := range segs {
		if ts, ok := s.(*widget.TextSegment); ok {
			b.WriteString(ts.Text)
		}
	}
	return b.String()
}

func TestHostsViewRendersHealthyRow(t *testing.T) {
	test.NewApp()
	svc := serviceWithStub(t, &stubHostService{}, []HostConfig{
		{Name: "vm-web", Address: "192.168.100.10"},
	})
	w := test.NewWindow(nil)
	defer w.Close()
	v := newHostsView(w, svc)
	w.SetContent(v.content())

	v.refresh()
	waitRefresh(t, v)

	if len(v.rows) != 1 || !v.rows[0].Healthy {
		t.Fatalf("rows = %+v", v.rows)
	}
	if got := segmentText(v.hostSegments(v.rows[0], colStatus)); got != "healthy" {
		t.Errorf("status cell = %q, want healthy", got)
	}
	if got := segmentText(v.hostSegments(v.rows[0], colInfo)); got != "vm-web" {
		t.Errorf("info cell = %q", got)
	}
	if !strings.Contains(v.summary.Text, "1 healthy") {
		t.Errorf("summary = %q", v.summary.Text)
	}
	if len(v.banner.Segments) != 0 {
		t.Error("banner must be empty with a valid config")
	}

	// Tapping Refresh re-runs the check and re-enables the button.
	test.Tap(v.refreshBtn)
	waitRefresh(t, v)
	if v.refreshBtn.Disabled() {
		t.Error("refresh button stayed disabled")
	}

	// Selecting a row invokes the host-select callback with the row's name.
	// Native sticky header: data rows start at index 0.
	selected := ""
	v.onHostSelect = func(name string) { selected = name }
	v.table.Select(widget.TableCellID{Row: 0, Col: 0})
	if selected != "vm-web" {
		t.Errorf("onHostSelect got %q, want vm-web", selected)
	}
}

func TestHostsViewDownRowShowsError(t *testing.T) {
	test.NewApp()
	svc := serviceWithStub(t, &stubHostService{rejectAuth: true}, []HostConfig{
		{Name: "vm-web", Address: "192.168.100.10"},
	})
	w := test.NewWindow(nil)
	defer w.Close()
	v := newHostsView(w, svc)
	w.SetContent(v.content())

	v.refresh()
	waitRefresh(t, v)

	if v.rows[0].Healthy {
		t.Fatal("auth-rejecting host must be down")
	}
	if got := segmentText(v.hostSegments(v.rows[0], colStatus)); got != "down" {
		t.Errorf("status cell = %q, want down", got)
	}
	if got := segmentText(v.hostSegments(v.rows[0], colInfo)); !strings.Contains(got, "Unauthenticated") {
		t.Errorf("info cell should carry the error, got %q", got)
	}
	if !strings.Contains(v.summary.Text, "1 down") {
		t.Errorf("summary = %q", v.summary.Text)
	}
}

func TestHostsViewConfigBanner(t *testing.T) {
	test.NewApp()
	svc := NewHostsService(t.TempDir() + "/missing.toml")
	w := test.NewWindow(nil)
	defer w.Close()
	v := newHostsView(w, svc)
	w.SetContent(v.content())

	text := segmentText(v.banner.Segments)
	if !strings.Contains(text, "Config problem") || !strings.Contains(text, "missing.toml") {
		t.Errorf("banner = %q, want config problem + path", text)
	}
	if rows := v.svc.ListHosts(); rows != nil {
		t.Errorf("no config must yield no rows, got %+v", rows)
	}
}

// The sidebar pane is a constant 360px; the hosts table must fit inside it
// or its cells paint over the right pane (owner click-test, 2026-12-17).
func TestSidebarTableFitsFixedPane(t *testing.T) {
	sum := float32(0)
	for _, w := range hostColumnWidths {
		sum += w
	}
	if sum > 355 {
		t.Errorf("host column widths sum to %v, must fit the 360px sidebar", sum)
	}
}

func TestFixedWidthMinSize(t *testing.T) {
	test.NewApp()
	fw := newFixedWidth(widget.NewLabel("x"), 360)
	if got := fw.MinSize().Width; got != 360 {
		t.Errorf("fixedWidth MinSize width = %v, want 360", got)
	}
}
