package main

import (
	"flag"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
)

func main() {
	configPath := flag.String("config", DefaultConfigPath(), "hosts.toml path")
	flag.Parse()

	a := app.New()
	w := a.NewWindow("s9s")
	w.Resize(fyne.NewSize(1000, 640))

	svc := NewHostsService(*configPath)
	v := newHostsView(w, svc)

	w.SetContent(v.content())
	w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyF5 {
			v.refresh()
		}
	})

	v.refresh() // initial load
	w.ShowAndRun()
}
