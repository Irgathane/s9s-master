package main

import (
	"context"
	"flag"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/eneso/s9s-core/pkg/types"
)

type appState int

const (
	stateHosts appState = iota
	stateUnits
	stateUnitFile
	stateLogs
)

func main() {
	configPath := flag.String("config", DefaultConfigPath(), "hosts.toml path")
	flag.Parse()

	a := app.New()
	w := a.NewWindow("s9s")
	w.Resize(fyne.NewSize(1200, 720))

	hostsSvc := NewHostsService(*configPath)
	unitsSvc := NewUnitsService(nil) // client set per-host

	// Shared state
	var currentState appState = stateHosts
	var selectedHost string
	var selectedUnit types.Unit

	// Views
	hostsView := newHostsView(w, hostsSvc)

	var unitsView *unitsView
	var unitFileView *unitFileView
	var logsView *logsView

	var rebuildContent func()

	hostsView.onHostSelect = func(name string) {
		selectedHost = name
		currentState = stateUnits
		rebuildContent()
	}

	rebuildContent = func() {
		switch currentState {
		case stateHosts:
			w.SetContent(hostsView.content())
			w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
				if ev.Name == fyne.KeyF5 {
					hostsView.refresh()
				}
			})

		case stateUnits:
			hostRef := hostsSvc.HostRef(selectedHost)
			client, err := hostsSvc.ClientForHost(selectedHost)
			if err != nil || client == nil {
				// fallback to hosts view with error
				currentState = stateHosts
				hostsView.showConfigProblem()
				w.SetContent(hostsView.content())
				return
			}
			unitsSvc.client = client

			if unitsView == nil {
				unitsView = newUnitsView(w, selectedHost, unitsSvc, hostRef, func(u types.Unit) {
					selectedUnit = u
					currentState = stateUnitFile
					rebuildContent()
				})
			} else {
				unitsView.svc = unitsSvc
				unitsView.hostRef = hostRef
				unitsView.refresh()
			}

			w.SetContent(unitsView.content())
			w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
				if ev.Name == fyne.KeyF5 {
					unitsView.refresh()
				}
				if ev.Name == fyne.KeyEscape {
					currentState = stateHosts
					rebuildContent()
				}
			})

		case stateUnitFile:
			if unitFileView == nil {
				unitFileView = newUnitFileView(w, func() {
					currentState = stateUnits
					rebuildContent()
				})
			}
			client, err := hostsSvc.ClientForHost(selectedHost)
			if err != nil || client == nil {
				currentState = stateHosts
				rebuildContent()
				return
			}
			unitsSvc.client = client

			resp, err := unitsSvc.GetUnit(context.Background(), hostsSvc.HostRef(selectedHost), selectedUnit.Name)
			if err != nil {
				unitFileView.setUnitFile(selectedUnit.Name, "Error loading unit file: "+err.Error())
			} else {
				unitFileView.setUnitFile(selectedUnit.Name, resp.UnitFileContent)
			}

			w.SetContent(unitFileView.content())
			w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
				if ev.Name == fyne.KeyEscape {
					currentState = stateUnits
					rebuildContent()
				}
			})

		case stateLogs:
			if logsView == nil {
				logsView = newLogsView(w, unitsSvc, hostsSvc.HostRef(selectedHost), selectedUnit.Name, func() {
					currentState = stateUnitFile
					rebuildContent()
				})
			} else {
				logsView.svc = unitsSvc
				logsView.hostRef = hostsSvc.HostRef(selectedHost)
				logsView.unitName = selectedUnit.Name
			}

			w.SetContent(logsView.content())
			logsView.start()

			w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
				if ev.Name == fyne.KeyEscape {
					currentState = stateUnitFile
					rebuildContent()
				}
			})
		}
	}

	// Initial load
	rebuildContent()

	w.SetCloseIntercept(func() {
		if logsView != nil {
			logsView.stopStream()
		}
		w.Close()
	})

	w.ShowAndRun()
}
