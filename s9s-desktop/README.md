# s9s-desktop — desktop GUI

Desktop GUI for the s9s project: **Fyne v2.8.4, pure Go**. No HTML, CSS or
JavaScript anywhere — every screen is Go code with Fyne widgets, so there is
no frontend directory, no bundler, no generated JS bindings and no `wails3`
CLI. (Wails v3.1.0 was used for M11 first; the owner switched to Fyne on
2026-12-12 to keep the project Go-only — see `docs/status.md` → Decisions.)

## What it does (M13)

Opens a window titled **s9s** and reads a hosts config (`hosts.toml`).

- **Hosts sidebar (fixed 360px wide, no drag divider):** checks every host's
  agent **concurrently** (3s timeout each) and shows host, healthy/down status
  (coloured) and info — hostname when healthy, the error text when down.
  A dead host shows its error in the table — never a hang, never a hidden row.
  A missing or broken config shows a yellow banner; the window still opens.
  **Refresh** button (disabled while checking) and **F5** re-check.
- **Host screen (M13):** sidebar + stats bar (CPU%, RAM%, disk, net — auto
  refresh 3s) and two tabs: **systemd** (unit list with filter/counts/state
  colours → unit file or live logs) and **Docker** (container list → live
  container logs). Logs support follow/pause, priority colours and export.
- Navigation: click host → tabs; click unit/container → logs; **Esc** back.
- Read-only: no control buttons yet (controls exist agent-side, gated by
  `confirm=true`, and arrive in the GUI later).

Uptime renders as the two most significant units (`5d 3h`, `3h 24m`, …).
Service wrappers (`hosts_service.go`, `units_service.go`,
`containers_service.go`) are pure Go over the core gRPC client; the `*_view.go`
files are the Fyne widget layer.

## Build and run

```sh
cd s9s-desktop
make build            # go build -trimpath -o bin/s9s-desktop .
make test             # go test ./...
./bin/s9s-desktop     # reads ~/.config/s9s/hosts.toml
./bin/s9s-desktop --config /path/to/hosts.toml   # dev/test path
```

`make run` builds and starts in one step.

### System requirements

A cgo toolchain is required (Fyne links GLFW). All X11/GL libraries are
present on a stock Ubuntu; the one development symlink that can be missing is
`libXxf86vm.so`:

```sh
sudo apt install libxxf86vm-dev     # only if the link step fails on -lXxf86vm
```

No GTK, WebKit or Node is needed.

## hosts.toml (controller side)

```toml
controller_private_key = "<base64 private key from s9s-keygen>"

[[hosts]]
name    = "vm1"
address = "192.168.122.10:5999"

[[hosts]]
name    = "vm2"
address = "192.168.122.11:5999"
```

Default path: `~/.config/s9s/hosts.toml` (override with `--config`).
`controller_private_key` is required and at least one `[[hosts]]` entry must
exist; each entry needs `name` + `address` and `address` alone can be a bare
port when `default_agent_port` is set. The key pair comes from
`cmd/s9s-keygen` in `s9s-core`. Optional `agent_port`/
`description`-style extras (`ssh_user`, `ssh_key`, `ca_file`) are reserved for
later features and parsed but unused today.

## Layout

```
main.go               app + window, --config flag, F5/Esc wiring, navigation
config.go             hosts.toml types + validation (pure Go)
hosts_service.go      concurrent agent health checks (pure Go)
units_service.go      systemd gRPC wrapper
containers_service.go container gRPC wrapper
ui.go                 hosts table, banner, refresh (Fyne widgets)
units_view.go         unit list + filter + counts
unitfile_view.go      read-only unit file viewer
logs_view.go          systemd live logs (follow/pause/export)
containers_view.go    container list + filter
container_logs_view.go container live logs
uptime.go             formatUptime helper
*_test.go             config, services (bufconn stubs), fyne/test UI harness
Makefile              build / run / test / fmt / vet / clean
```

## Tests

`make test` runs the pure-Go tests (config, services against in-memory gRPC
stubs) **and the Fyne UI harness** (`fyne.io/fyne/v2/test`): it taps the
Refresh button, types into the unit filter, selects table rows and asserts
banner/counts/cell text — headless, no pointer or display needed.

## Gates

`gofmt -l *.go`, `go vet ./...`, `go build ./...`, `go test ./...` — all clean.