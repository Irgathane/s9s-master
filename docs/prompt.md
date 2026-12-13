You are helping me build a terminal UI app in Go. I have no programming
experience — you write all the code. Rules for how we work:
- Deliver ONE milestone at a time, then stop and wait for my OK.
- Every milestone must compile and run. Give me exact build/run commands
  and a short checklist of what I should see on screen.
- Explain each change in 1-2 plain sentences. No code dumps of the whole app.
- If I paste an error, fix it before adding anything new.
- If you disagree with this spec or something is impossible, say so and
  propose an alternative BEFORE coding.

## Project
A k9s-style TUI for systemd services on Linux (Debian, systemd 252+).
Name: s9s. Read-only in v1: browse services, view unit files,
stream live logs.

## Hard constraints
- Go 1.22+. Only these libraries, pinned exactly:
  go get github.com/charmbracelet/bubbletea@v1.3.4
  go get github.com/charmbracelet/bubbles@v0.21.0
  go get github.com/charmbracelet/lipgloss@v1.1.0
  Do NOT use bubbletea v2 APIs. If unsure whether an API exists, read the
  downloaded module source in the Go module cache instead of guessing.
- No dbus libraries. Get all data by running systemctl/journalctl with
  os/exec and parsing output (prefer --output=json).
- Elm architecture: one model struct, Update(msg) with a type switch,
  View(). Small files: main.go, model.go, keys.go, styles.go, services.go,
  logs.go, views.go.
- Never block Update(). Fetch data inside tea.Cmd goroutines, deliver
  results as messages. Use exec.CommandContext for every subprocess.
  Every journalctl -f process MUST be killed when its view closes, the
  target service changes, or the app quits. No orphaned processes.
- Handle tea.WindowSizeMsg; the layout must adapt to terminal size.
- Fail gracefully with a readable in-UI message, never a panic: no
  systemd, permission denied (hint: user needs systemd-journal/adm group
  or root for logs), service disappeared, log stream ended.

## UI spec
List screen (the k9s-like main view):
- Header: app name + counts (total / running / failed).
- Table columns: NAME, LOAD, ACTIVE, SUB, DESCRIPTION.
  Color ACTIVE: running=green, failed=red, activating=yellow, inactive=dim.
- Data: systemctl list-units --type=service --all --output=json
  Auto-refresh every 2s via tea.Tick. Preserve cursor position (by unit
  name, not row index) and the active filter across refreshes.
- Keys: up/down + j/k, g/G (top/bottom), pgup/pgdn, enter = unit file
  view, l = live logs, / = filter, esc = clear filter, q / ctrl+c = quit.
  Footer always shows the available keys.
- Filter: / focuses a bubbles/textinput; live case-insensitive substring
  match on name+description. While the input is focused, letters type
  text — they must NOT trigger navigation. esc clears and unfocuses.

Unit file view (enter):
- Scrollable viewport showing `systemctl cat <unit>`, plus a small
  properties block from `systemctl show <unit>`: Description, LoadState,
  ActiveState, SubState, MainPID, FragmentPath.
- Keys: j/k/arrows scroll, g/G, esc back to list.

Live log view (l):
- Stream: journalctl -u <unit> -f -n 200 -o json --no-pager
  One JSON object per line. You MUST handle these gotchas:
  * MESSAGE is either a string OR an array of byte numbers — decode both.
  * __REALTIME_TIMESTAMP is a STRING of microseconds since epoch.
  * PRIORITY is a STRING "0".."7".
- Render each line as: HH:MM:SS + message, colored by priority with
  lipgloss: 0-3 red, 4 yellow, 7 dim, everything else default.
  Do NOT rely on journalctl's own ANSI coloring.
- Follow mode ON by default (auto-scroll to bottom). Scrolling up pauses
  follow; f or G resumes it. Cap the buffer at 5000 lines.
- esc back to list (kill the subprocess). If the stream dies, show
  "log stream ended — press r to restart", don't crash.

## Milestones
1. Skeleton: go mod init, pinned deps, header/footer render, q quits,
   resize handled. Verify Go >= 1.22 first; tell me how to install if not.
2. Service list: fetch, table, status colors, navigation, 2s refresh
   with cursor preserved.
3. Filter.
4. Unit file view.
5. Live logs: streaming, follow/scroll, priority colors, process cleanup.
6. Polish: consistent help footers, all error states, README with the
   key list, gofmt and go vet clean.

## Out of scope for v1 — do not build or scaffold
CPU/memory metrics, start/stop/restart actions, mouse support, config
files, remote hosts, non-systemd platforms.

Start with Milestone 1 now.

---

# Part 2 — v2: multi-host agent + desktop GUI

**Drafted 2026-12-09 by the assistant. Approved by the owner 2026-12-09.**
Part 1 above stays the source of truth for the v1 TUI, which
is complete and must not change behavior. The v1 out-of-scope list applies to
the TUI only; v2 deliberately adds remote hosts, control actions and config
files through the agent and GUI.

Owner decisions already made: Docker SDK v28.5.2 and gateway dropped (M7);
**Fyne v2.8.4** (pure Go, no HTML/CSS/JS) for the GUI — switched 2026-12-12,
after Wails v3.1.0 had been chosen 2026-12-09 over the more mature v2.17.2;
the owner prefers not to touch web files, so the WebView path is retired.

## Goal

Manage systemd services and Docker/Podman containers on several VMs from one
desktop GUI on the owner's PC:

- `s9s-agent` runs on each VM, exposes gRPC on port 5999, talks to local
  systemd and the Docker/Podman socket. Read-only RPCs plus control actions
  gated by explicit confirmation.
- `s9s-desktop` (Fyne v2.8.4, pure Go, no frontend files) connects to the
  agents: hosts, units, unit files, live logs, containers, container
  logs/stats, control actions with confirmation dialogs.
- `ansible-s9s-agent` deploys the agent to the VMs (last milestone).
- Network: static IPs on a dedicated bridge, no DHCP/mDNS (per root README).

## Hard constraints (v2)

- Go 1.26+ (this machine has 1.26.8).
- New dependencies only these, pinned exactly; anything else needs asking:
  - `github.com/BurntSushi/toml@v1.6.0` — agent/controller TOML config
  - `fyne.io/fyne/v2@v2.8.4` — GUI (desktop module only; its own transitive
    deps come pinned in `go.sum`, nothing else may be added on top)
  - s9s-core keeps its M7 pins (grpc v1.67.1, protobuf, docker v28.5.2,
    cobra v1.8.1, x/crypto v0.28.0).
- All subprocess rules from `contributing.md` §5 apply to the agent:
  `exec.CommandContext`, always `Wait()`, streams killed on close/unit
  change/shutdown, `Pdeathsig`, no orphans/zombies.
- **Auth (design):** the private key never leaves the controller. Every RPC
  carries gRPC metadata: public key, unix-micro timestamp, and an Ed25519
  signature over `full-method-name + SHA-256(request payload) + timestamp`.
  The agent checks: key is in `authorized_keys`, signature verifies,
  timestamp within ±300s. The README's "no clock dependency" refers to key
  validity (no rotation/expiry), not request freshness; VMs run NTP.
  Unauthenticated RPCs are rejected with `Unauthenticated`.
- **Control actions** (`ControlUnit`, `ControlContainer`) require
  `confirm=true`; the agent rejects `confirm=false`. The GUI must show a
  confirmation dialog naming the host, the target and the action; kill/remove
  of a container gets an extra destructive-action warning. Read-only views
  never send control requests.
- Failures are readable errors, never panics: agent unreachable, auth
  rejected, unit/container gone, stream ended, socket missing. One failing
  host or stream must not take down the GUI or the agent.
- The agent is a systemd service on the VMs; on this PC it runs in a terminal
  for development. It must shut down cleanly (SIGTERM) killing all streams.

## Module layout (M8 decision)

`s9s-core/internal/*` cannot be imported by separate modules. Move the shared
packages to public paths, keeping names and tests:

```
s9s-core/pkg/types/      (was internal/types)
s9s-core/pkg/auth/       (was internal/auth)
s9s-core/pkg/grpc/       (was internal/grpc; import with an alias)
s9s-core/pkg/systemd/    (was internal/systemd)
s9s-core/pkg/docker/     (was internal/docker)
s9s-core/gen/proto/      (already public, unchanged)
```

New modules: `s9s-agent/` and `s9s-desktop/`, each its own Go module, added to
`go.work`. `s9s/` (TUI) is untouched.

## Config files

Controller `~/.config/s9s/hosts.toml` and agent `/etc/s9s-agent/config.toml`
exactly as the s9s-core README shows (key material base64 Ed25519; agent dev
flag `--config <path>` overrides). Files with private keys are written 0600.
TOML parsing uses BurntSushi/toml; `ParseAuthorizedKeysFile` becomes real.

Reserved for later TLS (parsed but unused in the first v2 cut, so enabling it
needs no config migration): agent `[agent.tls] cert_file/key_file`, controller
per-host `ca_file`. Empty/absent = plaintext, today's behavior.

## Milestones (same rules as v1: one at a time, prove it runs, stop for OK)

8. **Core public API.** Move packages per layout above; all imports/tests
   updated; `gofmt`/`vet`/`build`/`test` green; prove a *separate* module can
   import `pkg/...` (throwaway consumer in the workspace, removed after).
9. **Agent skeleton + systemd read-only.** TOML config, auth interceptor,
   `HostService` + `SystemdService` ListUnits/GetUnit/StreamLogs. Runs on this
   PC against real systemd; verified with the gRPC client + live checks;
   negative auth tests (unknown key, bad signature, stale timestamp rejected).
10. **Agent containers + controls.** DockerService read RPCs against real
    Podman (`s9s-hello` fixture), ControlUnit/ControlContainer with
    confirm enforcement, clean SIGTERM shutdown, process hygiene checks.
11. **Desktop skeleton.** Fyne v2.8.4 window opens on this PC; loads
    hosts.toml; shows hosts + health from a running agent. Build/run commands
    verified here. System deps: the cgo toolchain plus the X11/GL dev symlinks
    Fyne's GLFW links against — `libxxf86vm-dev` is the one missing on this
    machine (owner installs `sudo apt install libxxf86vm-dev`, command handed
    over 2026-12-12; no GTK/WebKit, no wails3 CLI, no generated bindings).
    The Wails v3.1.0 build of M11 (delivered 2026-12-12) was replaced by the
    pure Go Fyne app at the owner's request the same day.
12. **Desktop systemd views.** Unit list (counts, state colors, filter),
    unit-file view, live logs with follow/pause and priority colors — behavior
    parity with the TUI where it makes sense.
13. **Desktop containers + controls.** Container list, logs, stats; control
    actions with confirmation dialogs; all error states from the constraints.
14. **Ansible role + polish.** Role deploys agent binary + config + systemd
    unit to a VM; READMEs and key/action lists; final gates; owner review.

GUI screen verification: the assistant builds and unit-tests; the **owner**
runs the app and checks a short on-screen checklist per milestone (the
assistant cannot click a GUI). Every milestone report says exactly what to
click and what should appear.

## Out of scope for the first v2 cut — do not build or scaffold

SSH fallback transport · remote mode for the TUI · non-systemd agents ·
Windows/macOS agents · users/RBAC beyond the key list · metrics history or
storage · TLS transport (see open question) · mobile/web clients.

## Open questions (resolve at the milestone where they bite)

1. ~~Transport encryption.~~ Decided 2026-12-09 (owner): TLS comes **later**;
   v2 config reserves optional TLS fields from the start so it is a drop-in
   addition plus an Ansible re-deploy. Plaintext on the isolated bridge is
   acceptable for the first v2 cut; signatures give authenticity/integrity.
2. ~~Wails v3 rough edges.~~ Decided 2026-12-09 (owner): if v3.1.0 blocks M11,
   fall back to v2.17.2 — report first, no hacking around it. Superseded
   2026-12-12: the owner asked for no HTML/CSS/JS at all, so the GUI moved to
   Fyne v2.8.4 and both Wails fallbacks are retired.
3. **Agent on this PC.** Development agent runs in a terminal; whether this
   PC also gets a permanent agent (it is a systemd machine with Podman) is
   the owner's call at M9.
