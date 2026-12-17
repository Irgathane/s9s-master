# Status

**Last updated:** 2026-12-17
**Milestone in progress:** M14 (ansible-s9s-agent) — M13.1 approved 2026-12-17. **v1 TUI is complete.**
**Spec:** [`prompt.md`](prompt.md) (v1) · **How we work:** [`../contributing.md`](../contributing.md)

This is the only progress tracker for the whole project (TUI, core, and the
planned agent/GUI). It lives in root `docs/`; the duplicate copies that used to
sit in `s9s/` were removed 2026-12-09. Update it in the same change that changes
the state, and record *evidence*, not intentions.

## Current state

| Part | State |
| --- | --- |
| `s9s/` (v1 TUI) | Go module `s9s`: seven source files, six test files, `README.md`, pinned dependencies, verification harness in `tools/ptycheck.py`. No git repo yet. |
| `s9s-core/` (shared module) | **Builds and tests green 2026-12-09 (M7).** Proto + gRPC client, Ed25519 auth + keygen, local systemd and Docker/Podman clients. Agent/GUI not started. |
| `s9s-agent/` | **M10 delivered 2026-12-12**: systemd + container RPCs (read + confirm-gated controls), signed-request auth, live-verified incl. full container lifecycle on Podman. |
| `s9s-desktop/` | **M13 committed 2026-12-14 on Fyne v2.8.4**: host sidebar + stats bar (CPU/RAM/Disk/Net), two tabs (systemd Logs / Docker Logs) with filterable tables, live log streaming (follow/pause/export, priority colors), read-only per spec. Host stats auto-refresh 3s from /proc. Gates green; E2E verified with real agent. |
| `ansible-s9s-agent/` | Planned — nothing scaffolded (M14). |
| Milestone 1 — skeleton | **Delivered 2026-11-24** |
| Milestone 2 — service list | **Delivered 2026-11-24** |
| Milestone 3 — filter | **Delivered 2026-11-24** |
| Milestone 4 — unit file view | **Delivered 2026-11-24** |
| Milestone 5 — live logs | **Delivered 2026-11-24** |
| Milestone 6 — polish | **Delivered 2026-11-25**; owner moved on to v2 work 2026-12-09 |
| Milestone 7 — s9s-core repair | **Delivered 2026-12-09, approved** (Podman fully live-verified) |
| Milestone 8 — core public API | **Delivered 2026-12-09, approved** |
| Milestone 9 — agent skeleton + systemd read-only | **Delivered 2026-12-10, approved** |
| Milestone 10 — agent containers + controls | **Delivered 2026-12-12, approved** |
| Milestone 11 — desktop skeleton | **Committed 2026-12-12** (Wails v3.1.0 delivered, re-delivered on Fyne v2.8.4, committed) |
| Milestone 12 — desktop systemd views | **Committed 2026-12-14** (unit list/filter/colors, unit file view, live logs with follow/pause/priority colors/export, read-only) |
| Milestone 13 — desktop container views | **Committed 2026-12-14** (host sidebar + stats bar, systemd/Docker tabs, container list with filter/colors, live container logs follow/pause/export, read-only) |
| Milestone 13.1 — test-suit (VM infra) | **Approved 2026-12-17** (VMs up, agents deployed, desktop verified against them; owner approved after click-test fixes + log view improvements) |

### Environment — current machine (verified 2026-12-09 by running the commands)

| Fact | Value | How checked |
| --- | --- | --- |
| Go | `go1.26.8 linux/amd64` | `go version` |
| systemd | `259 (259.5-0ubuntu3.4)` | `systemctl --version` |
| Podman | `5.7.0`, socket **not active** | `podman --version`, socket path check |
| Journal access | user `eneso` is in group `adm` | `id -nG` |
| buf | `1.76.0` in `~/go/bin` (plus `protoc-gen-go`, `protoc-gen-go-grpc`) | `buf --version`, `ls ~/go/bin` |

The v1 work below happened on a different machine (user `scope`, Go 1.22.2,
systemd 255); its environment table is kept as history.

### Environment — v1 machine (verified 2026-11-24 by running the commands)

| Fact | Value | How checked |
| --- | --- | --- |
| Go (system) | `go1.22.2 linux/amd64` | `go version` |
| Go (used to build) | `go1.23.0`, downloaded automatically | `go version` inside the module |
| systemd | `255 (255.4-1ubuntu8.18)` | `systemctl --version` |
| Journal access | user `scope` is in group `adm` (no root needed for logs) | `id -nG` |
| Terminal | `TERM=xterm-256color` | `echo $TERM` |
| `tmux` | not installed | `which tmux` |

Both minimums in the spec (Go 1.22+, systemd 252+) are met, so no
installation step was needed. The system Go is 1.22.2, but the pinned
`bubbles v0.21.0` declares `go 1.23.0`, so `go.mod` pins
`go 1.23.0` + `toolchain go1.23.0` and Go downloads that toolchain on first
build (`GOTOOLCHAIN=auto`, the default). No global install required.

## Milestones

| # | Milestone | State | Evidence | Notes |
| --- | --- | --- | --- | --- |
| 1 | Skeleton: `go mod init s9s`, pinned deps, header/footer, `q` quits, resize | Delivered 2026-11-24 | `gofmt`/`go vet` clean, build ok; `tools/ptycheck.py` all green at 24x6, 60x15, 100x30, 140x40; resize 100x30→70x20 redraws; `q` and `ctrl+c` exit 0; unknown keys ignored |
| 2 | Service list: fetch, table, status colors, navigation, 2s refresh preserving cursor | Delivered 2026-11-24 | `go test ./...` green (decode, 6-200 column widths, layout height 3-40, cursor maths); `tools/ptycheck.py` green: counts match systemctl, j/k/g/G/pgup/pgdn, cursor survives a 2.6s refresh, resize keeps cursor, green/dim colours present, missing systemctl shows a banner and still quits | Real data: 177 services, 32 running, 0 failed on this machine |
| 3 | Filter: `/` textinput, live case-insensitive match, `esc` clears | Delivered 2026-11-24 | `go test ./...` green (matching on name+description, esc/enter, typing `j k g G f q` never navigates or quits, filter survives refresh); `tools/ptycheck.py` green: real list narrows to the expected matches, letters appear in the input, esc restores the full list, "no services match" shown, refresh keeps both input and rows | Filter stays while the list refreshes; counts in the header stay whole-system |
| 4 | Unit file view: `systemctl cat` + `systemctl show` properties, scroll | Delivered 2026-11-24 | `go test ./...` green (`systemctl show` parsing incl. values with `=`, 6-200 column widths, 3-40 row heights, scroll clamps, stale results ignored); `tools/ptycheck.py` green: real properties and real file text on screen, `j`/`G`/`g` scroll, `esc` back, not-found unit explained, error body replaces the view | File is wrapped, not cut; missing unit file is data, not an error |
| 5 | Live logs: stream, follow/scroll, priority colors, clean process shutdown | Delivered 2026-11-24 | `go test ./...` green (string+array MESSAGE, µs timestamps, null/garbage skipped, priority colours, 6000-line cap, follow/pause/resume, stale streams, double close); `tools/ptycheck.py` green against a fake journalctl (all four priority colours on screen, byte-array line shows "hi", stream end banner, `r` restarts, 6000-line burst keeps the newest and drops the oldest, resize) **and** against the real journal; process dies on `esc`, on `q`, and on SIGKILL; no zombies | 113 screen checks; real data on this box is priority 6 strings |
| 6 | Polish: consistent footers, all error states, README key list, `gofmt`/`go vet` clean | Delivered 2026-11-25 | `README.md` written and checked against the real footers; temporary `WxH` readout removed and a test asserts it stays gone; log view now explains a dying stream (`reason` line) and a permission failure (`systemd-journal`/`adm` hint); `journalctl` missing shows its own banner, and a permission failure shows the reason plus the group hint; `gofmt`/`go vet` clean; 127 screen checks, 0 failures | Size readout removal verified at 110/70/40/24/160 columns |
| 13.1 | test-suit VM infra: libvirt VMs (java / docker-java), cloud-init, agent deploy, desktop verified against real remote workloads | Delivered 2026-12-15 | Both VMs provisioned (cloud-init done; dummy1-3 active on both; Docker CE + spam1/spam2 running on vm2); agents installed as systemd services on :5999; signed-RPC live check: health, 167/170 services incl. 3 dummy each, containers, 3 live systemd log lines (vm1) + 3 container log lines (vm2); vm1 container RPCs correctly Unavailable (no socket); **desktop screenshot: 2 hosts · 2 healthy · 0 down** with real VM hostname/OS/uptime; gates green in 4 modules; script syntax checked | Fixed 5 script bugs found by running: jars dir in VM loops, non-idempotent vms-create, docker-ce without apt repo, missing spam containers, sed `&`/indent corruption, grep line-vs-multiline IP extraction; agent config must be readable by service user (chown ubuntu) |
| 13 | Desktop container views + host stats (Fyne): tabs, container list/logs, stats bar; proto HostInfo +7 resource fields | Committed 2026-12-14 (ec63257) | Per commit: gates green 4 modules; E2E agent+desktop screenshot with live data | Read-only; controls GUI-side later |
| 12 | Desktop systemd views (Fyne): three-pane layout, unit filter/counts/colors, unit file, live logs follow/pause/export | Committed 2026-12-14 (27339ec) | Per commit: gates green; navigation Hosts→Units→UnitFile↔Logs, Esc/F5 | |
| 11 | Desktop skeleton: Wails v3.1.0 window, hosts.toml loader, concurrent health checks, plain HTML/CSS/JS hosts view | Delivered 2026-12-12 | Gates green in all 4 projects (8 test packages; desktop tests use `-tags purego`); root make build/test green. **GUI screenshot-verified on this PC** (spectacle): healthy row shows real agent info (workpc, Ubuntu 26.04, uptime, agent 0.1.0), dead host shows red badge + RPC error, missing-config shows a wrapping warning banner with the expected path; refresh button present; processes cleaned after | Built with the **purego backend** (CGO_ENABLED=0 -tags purego): GTK4/WebKitGTK6 runtime libs already present, no installs needed; wails3 CLI v3.1.0 installed the same way. Found+fixed core nil-pointer panic on sparse pb responses (nil Host/Info/Unit) with regression test |
| 10 | Agent containers + controls: DockerService (list/inspect/logs/stats), ControlUnit + ControlContainer with confirm enforcement, docker streams in shutdown | Delivered 2026-12-12 | Gates green in all 3 projects (7 test packages ok, root make build/test green). **Live on Podman 5.7**: list (2 containers, states mapped), inspect (4517-byte config), confirm=false → FailedPrecondition for both control kinds, disposable busybox container lifecycle **created→start→running→stats (mem 1.3 MB/64 GB, pids 1)→stop→exited→remove→gone** entirely via signed RPCs, 3 log lines from s9s-hello, ControlUnit on nonexistent unit → success=false exit 5 (no state change); SIGTERM clean, pgrep journalctl/agent clean; disposable container removed by the remove RPC, s9s-hello fixture kept | busybox:latest pulled (~4 MB) for the controllable fixture; hello image is scratch-based (no shell) so it cannot hold a running state |
| 9 | Agent skeleton + systemd read-only: new `s9s-agent` module, TOML config, signed-request auth, HostService + SystemdService (ListUnits/GetUnit/StreamLogs) | Delivered 2026-12-10 | All gates green in all 3 projects (gofmt empty, vet/build clean, tests: s9s 1 pkg, core 5 pkgs, agent 1 pkg incl. 6 bufconn end-to-end auth tests); root `make build test` green. **Live on this PC**: agent on 127.0.0.1:5999 with keygen-generated keys; signed client got HealthCheck (workpc, Ubuntu 26.04, kernel 7.0.0-48), ListUnits **228 services / 40 running**, GetUnit accounts-daemon.service (2170-byte file), StreamLogs 5 real journal lines + clean end, follow stream opened/closed; SIGTERM → "closing log streams" → "stopped"; `pgrep -x journalctl` and `pgrep -x s9s-agent` clean; scratch client + temp keys removed | ControlUnit answers Unimplemented (M10); negative auth proven: no metadata, unknown key, stale (400s) timestamp, unauthenticated stream all rejected |
| 8 | Core public API: `internal/*` → `pkg/*`, imports updated, external-module import proof | Delivered 2026-12-09 | `gofmt -l .` empty, `go vet`/`go build` clean, `go test -count=1 ./...` green (5 packages, 35 cases incl. new `TestNewClientWithoutOpts`); throwaway consumer module in /tmp (separate module, `replace` to s9s-core) imported **all five pkg packages + gen/proto** and ran: types/auth/systemd/docker/grpc/proto all OK, Podman socket found; consumer removed after; root `make build test` green | Found+fixed: `grpc.NewClient` needs explicit transport credentials on newer grpc (consumer resolved v1.85.0 via MVS vs core's v1.67.1) — client now defaults to plaintext per spec, caller opts override for future TLS |
| 7 | s9s-core repair: proto wiring, real log streaming, Docker v28 + Podman client, auth fix, tests, one tracker/one spec | Delivered 2026-12-09 | `make proto` regenerates with local plugins (no network, exit 0 twice); `gofmt -l .` empty, `go vet ./...` clean, `go build ./...` ok, `go test -count=1 ./...` green — 34 test cases across 5 packages (types, systemd incl. real journal fixture + fake-journalctl stream/kill/stderr tests, docker mapping + Podman fallbacks, auth roundtrips + no-private-key-leak test, grpc pb conversions); keygen `generate` + `public-key` ran successfully; TUI regression: build + 54 tests green, gofmt/vet clean; root `make build` + `make test` green for both projects (new `s9s/Makefile`); `pgrep -x journalctl` clean after tests | Docker SDK upgraded v27.1.0 → v28.5.2+incompatible (owner decision); grpc-gateway dropped (owner decision); live Podman check **not run** — socket not active; `golangci-lint` not installed, root `make lint` not run; TUI ptycheck not re-run (TUI code untouched) |

## Next step

**Milestone 14 — ansible-s9s-agent.** Ansible role to deploy agent + keys on
targets, replacing M13.1's manual install; controller `hosts.toml` managed by
Ansible.

The v1 out-of-scope list (CPU/memory metrics, start/stop/restart actions, mouse
support, config files, remote hosts, non-systemd platforms) applies to the
**v1 TUI only**; v2 deliberately adds remote hosts, control actions and config
files via the agent, and the TUI itself stays untouched.

## Decisions

- Project, Go module path and binary are all named `s9s`. The spec's old
  working name `svctui` is retired and appears nowhere.
- The working method is a project skill at
  `.opencode/skills/careful-engineering/SKILL.md`, so OpenCode loads it
  automatically for this project.
- `go.mod` pins `go 1.23.0` and `toolchain go1.23.0` because the pinned
  `bubbles v0.21.0` requires it. The toolchain is fetched automatically;
  the system Go stays 1.22.2.
- The header carries the counts from Milestone 2 on: total units, units with
  `sub == "running"`, units with `active == "failed"`. It says
  "loading services…" until the first successful fetch, rather than claiming
  zero services.
- The footer's right-hand `WxH` readout was a temporary aid to prove resize
  handling. It was removed in Milestone 6 (2026-11-25); the footer now spends
  the whole line on hints.
- Screen verification is done with `tools/ptycheck.py` (a pty that answers
  terminal queries), because `tmux` is not installed here.
- Milestones are delivered strictly in the spec's order; no milestone is
  merged into another.
- Dependencies are pinned to the exact versions in the spec; adding any
  other module requires asking first.
- Tests use captured real `systemctl`/`journalctl` output as fixtures rather
  than hand-written JSON.
- "running" in the header counts units with `sub == "running"`, because that
  is systemd's word for it. The ACTIVE *colour* is keyed on `active`
  (`active`/`failed`/`activating`/`inactive`), with `running` accepted as a
  synonym in case a future systemd reports it there.
- On narrow terminals the table drops columns rather than squeezing them:
  LOAD first, then SUB, then ACTIVE. NAME always stays.
- The filter matches name *or* description, case-insensitively, and is a plain
  substring (no regex). Header counts stay whole-system so the totals do not
  change meaning while filtering.
- `enter` applies the filter and closes the input; `esc` clears and closes it.
  While the input is open every letter is text — including `q`, `j`, `k`, `g`,
  `G` and `f` — and only `ctrl+c` still quits.
- The footer's hint list order is also its drop order on narrow terminals:
  the last hint before `quit` disappears first. So `quit` always survives,
  the unit view lists `esc back` first, and the list view keeps
  `esc clear` and `enter unit file` ahead of navigation hints.
- `enter` opens the unit file view for the selected (visible) unit. The view
  shows the six properties from `systemctl show` and then `systemctl cat`,
  wrapped to the terminal width instead of cut, so long `ExecStart=` lines
  stay readable.
- `pgup`/`pgdn` also scroll the unit file. The spec lists `j/k/arrows/g/G`
  for that view; the page keys are the same ones the list already uses and
  omitting them would make long unit files painful.
- Log lines are one terminal row each, truncated with `…`; control characters
  inside a message become spaces so one entry cannot break the layout. Long
  stack traces lose their tails — acceptable for v1, wrapping would need
  variable-height scrolling.
- Follow mode is a flag, not a scroll offset: while following, the window is
  always the newest `rows` lines. Scrolling up captures the current bottom as
  the offset and pauses; scrolling back to the bottom or pressing `f`/`G`
  resumes. `g` pauses at the oldest line.
- `r` restarts the **log stream** with a fresh `-n 200` and clears the old
  lines. Its footer label is `r restart log` and the banner says "press r to
  restart it" — not "restart service": s9s never restarts services, and a
  label that says otherwise would be a lie.
- When the stream dies on its own, its last stderr line is shown under the
  banner, and a permission problem adds the `systemd-journal`/`adm` hint.
  Our own kill is deliberately silent — no "ended" noise when you press `esc`.
- The footer's temporary `WxH` debug readout is gone (2026-11-25). Hints now
  get the whole line, and a screen check fails if the readout ever returns.
- The stream is killed in `quit()`, so every quit path (list, unit view, log
  view, filter input) goes through it.
- A unit with no file (`LoadState=not-found`) is not an error: its properties
  are real and the file area says `No files found for <unit>.` A hard failure
  (no systemctl, timeout) replaces the whole body with one banner line.
- Only the list view exists so far, so the refresh simply runs. Whether it
  should pause while the unit-file/log view is open is still an open question.

### Milestone 7 decisions (2026-12-09)

- One tracker, one spec: root `docs/` holds `prompt.md` (v1 spec) and this file.
  The byte-identical duplicates `s9s/prompt.md`, `s9s/status.md`, `docs/README.md`
  were deleted; `s9s/README.md` remains the TUI user doc.
- Docker SDK pinned at `v28.5.2+incompatible` (owner chose upgrade over adapting
  to v27). The half-written client targeted a mix of v28 and nonexistent APIs;
  every signature was re-verified against the module cache before rewriting.
- grpc-gateway generation dropped (owner decision): nothing used it, the plugin
  was not installed, and remote buf plugins need network. `buf.gen.yaml` now uses
  the local `protoc-gen-go`/`protoc-gen-go-grpc` only.
- `buf.yaml` lives in `proto/` so that directory is the buf module root;
  `make proto` runs `buf generate proto` and emits flat into `gen/proto/`.
  `go_package` is `github.com/eneso/s9s-core/gen/proto;v1`, matching the layout.
- The gRPC client imports the generated package as `pb`; the stream interfaces
  (`SystemdLogStream`, `DockerLogStream`, `DockerStatsStream`) live in
  `internal/types` so local clients and the gRPC client share one definition.
- The systemd log decoder is a port of the proven v1 TUI decoder
  (`s9s/logs.go`): MESSAGE string-or-byte-array, µs-string timestamps, string
  PRIORITY, message-less entries skipped. `IsTail` is true for the first
  `TailLines` entries (journalctl emits no tail/follow marker).
- journalctl takes one `-p` level or range, not a set; priority sets from the
  proto are filtered client-side after decoding instead.
- Podman support: with `DOCKER_HOST` unset, the Docker client probes
  `/var/run/docker.sock`, `$XDG_RUNTIME_DIR/podman/podman.sock`,
  `/run/podman/podman.sock` and fails with the `systemctl --user enable --now
  podman.socket` hint if none exists. TTY containers get raw-line log reading,
  non-TTY the 8-byte framed protocol; blkio ops matched case-insensitively and
  CPU-count fallbacks added for Podman's sparser stats.
- Auth: `BuildAuthMetadata` sends **only the public key**. The previous code put
  the private key in gRPC metadata — a credential leak, removed. The
  challenge-response handshake itself is not implemented yet (agent milestone).
- Streaming calls (logs, stats) carry no call timeout; the stream context is
  cancelled in `CloseSend`, which also reaps the process (`sync.Once` around
  `Wait`). Unary calls keep the 30s default timeout.

### Milestone 9 decisions (2026-12-10)

- Signing layout (both sides, `auth.RequestSigningMessage`): full method name
  + `\n` + hex SHA-256 of the serialized request + `\n` + decimal µs timestamp.
  Window ±300s (`auth.RequestTimeWindow`); `now` is a parameter so tests fake
  time. Rejected requests get gRPC `Unauthenticated`.
- Client signing lives in `pkg/grpc` (`NewClientWithToken` + `authCtx` on every
  RPC), not interceptors: a stream client interceptor cannot see the request
  message. Server side: unary interceptor + the same `verifyRPC` helper called
  at the top of streaming handlers.
- `s9s-keygen auth-config` now emits `[[agent.authorized_keys]]` (was
  `[[keys]]`) so its output merges directly into the agent config;
  `auth.ParseAuthorizedKeysFile` parses that format for real (BurntSushi/toml
  v1.6.0 added to core, the spec's pinned TOML lib).
- Agent shutdown closes tracked log streams **before** GracefulStop — a
  `journalctl -f` never ends on its own, so GracefulStop alone would hang;
  5s deadline then hard Stop.
- Agent config: `[agent] listen_addr` + `[[agent.authorized_keys]]` + reserved
  `[agent.tls]` (parsed, unused). Config with zero/invalid keys is rejected at
  load — an agent that would reject everything is a configuration error.
- `ControlUnit` stays `Unimplemented` until M10 (embedded
  `UnimplementedSystemdServiceServer`); the read-only milestone cannot change
  system state even by accident.
- Agent module uses `replace ../s9s-core` for standalone builds; go.work lists
  all three modules; root Makefile PROJECTS includes s9s-agent.

### Milestone 10 decisions (2026-12-12)

- Control RPCs reject `confirm=false` with `FailedPrecondition` **before**
  touching systemd or the container socket; the GUI confirmation dialog (M13)
  is the only intended producer of `confirm=true`.
- A host without a container socket still starts and serves systemd; the
  DockerService answers `Unavailable` with the podman.socket hint. The client
  is created once at startup and logged if absent.
- Docker log/stats streams are tracked like journal streams and closed by
  `Shutdown` before GracefulStop (same hang-avoidance reason).
- Control-path tests never change system state: confirm-rejection tests plus
  a confirmed control on a *nonexistent* unit (full auth→exec→error-response
  path, exit 5). Positive container lifecycle was proven live on a disposable
  busybox container that the remove RPC deleted afterwards.
- `quay.io/podman/hello` is scratch-based (no shell/sleep): fine as a log
  fixture, useless for holding a running state — hence busybox for lifecycle.

### Milestone 11 decisions (2026-12-12)

- **purego backend** for Wails v3 on Linux (`CGO_ENABLED=0 -tags purego`):
  dlopens GTK4/WebKitGTK6 at runtime; the runtime libs were already installed,
  so no system changes were needed. The cgo backend (dev headers) and the
  pre-approved v2.17.2 fallback remain the escape hatches if purego misbehaves.
  The wails3 CLI is installed the same way (`-tags purego`).
- Frontend is plain HTML/CSS/JS in `frontend/dist/`, no bundler; generated JS
  bindings are **committed** (regenerate with `make bindings` after service
  changes) so a fresh clone runs without the CLI.
- `--config` flag on the desktop for development/tests; default stays
  `~/.config/s9s/hosts.toml`.
- Host checks run concurrently with a 3s per-host timeout; a dead or
  auth-rejecting host becomes an error row, never a hang or a hidden host.
- GUI verification on this PC uses `spectacle --background --nonotify`
  screenshots inspected by the assistant; the owner still clicks the
  per-milestone checklist (assistant cannot click).
- The GUI stack is **Fyne v2.8.4**, not Wails (owner decision 2026-12-12; the
  owner prefers not to maintain HTML/CSS/JS at all). Pure Go widgets: no
  frontend files, no WebKit/GTK, no generated bindings, no wails3 CLI.
  `config.go`/`hosts_service.go` were already Wails-free and survived the
  switch unchanged; `main.go` + new `ui.go` + `uptime.go` replaced the
  WebView entrypoint, and `frontend/` was deleted.
- Fyne needs cgo plus the X11/GL dev symlinks its GLFW links against. One
  package is missing on this machine: `libxxf86vm-dev` (runtime lib present,
  no `.so` link) — owner installs `sudo apt install libxxf86vm-dev`. Until
  then, local builds and tests work with
  `CGO_LDFLAGS="-L$HOME/lib" go build|test` (symlink `~/lib/libXxf86vm.so`
  → the installed `libXxf86vm.so.1`).
- Fyne v2.8.4 API facts worth remembering: `RichText.Segments` takes
  `*widget.TextSegment` pointers; label alignment is `fyne.TextAlignTrailing`;
  `widget.Table` has no `ShowSeparator` field.
- **M13.1 test-suit (VM test infra)**: libvirt VMs on dedicated bridge
  172.197.29.0/24 (unusual subnet to avoid conflicts); Ubuntu 24.04
  server cloud-img base; cloud-init provisioning (user-data + network-config);
  two profiles: `java` (OpenJDK 21 + 2-3 dummy systemd Java services) and
  `docker-java` (java profile + Docker CE + 2 busybox log-spamming containers);
  libvirt network `s9s-test` with static IPs 172.197.29.10/11; `make vms-up`
  clones qcow2 + generates cloud-init ISO; `make vms-destroy` removes VMs +
  volumes; `make gen-hosts-toml` emits desktop `hosts.toml` with VM IPs:5999;
  agent port 5999 on VMs (M14 deploys agent via Ansible); Java services are
  simple `java -jar` systemd units writing timestamped logs to stdout/stderr;
  everything re-runnable from scratch (fresh VMs each session).
- Core fix found by desktop tests: pb→types converters now tolerate nil
  Host/Info/Unit/Container submessages (zero values, no panic).
- **Ubuntu 26.04 VM prereqs (2026-12-15, owner-verified):** `qemu-kvm` no
  longer exists; installed `qemu-system-x86 qemu-utils cloud-image-utils`
  instead (libvirt/groups/KVM already present). No host JDK: owner authorized
  container compiles — `build-java-services.sh` falls back to
  `podman run eclipse-temurin:21-jdk-jammy` when `javac` is absent.
- **Fyne UI harness (2026-12-15, owner request):** `fyne.io/fyne/v2/test`
  drives the real widgets headless — `test.Tap` on Refresh, `test.Type` into
  the unit filter, `table.Select` for row callbacks, banner/counts/cell-text
  assertions (`ui_test.go`, `units_view_test.go`, 5 tests). The test driver
  runs `fyne.Do` synchronously, so concurrent refreshes are testable by
  polling `checking`. No pointer automation (ydotool/MCP) needed for
  regression; spectacle screenshots remain the visual proof.

### Milestone 13.1 decisions (2026-12-15)

- Agent deploy on VMs is **manual for now** (scp binary + config + systemd
  unit, `User=ubuntu`); M14's Ansible role replaces it. Config file must be
  owned/readable by the service user — root-owned 0600 crash-loops the agent.
- VM profiles: `java` = 3 dummy systemd Java services; `docker-java` = same +
  Docker CE (apt repo set up in cloud-init runcmd, since `packages:` runs
  before any repo exists) + 2 busybox log-spam containers (stdout + stderr).
- `create-vm.sh` is idempotent (skip if defined + disk exists); VM loops skip
  non-VM dirs (`jars`); IP extraction uses `grep -z` (addresses: and the IP
  are on separate lines); sed replacements escape `&` and carry no leading
  indent (template supplies it).
- JARs build in a Podman JDK container when no host javac (owner decision);
  class names are capitalized (Dummy1.java) while jars stay lowercase.
- Test VMs are disposable: `make vms-destroy` + `vms-up` recreates from
  scratch; stale SSH known_hosts entries for the VM IPs must be removed after
  recreation (new host keys).

### M13.1 review fixes (2026-12-15, owner click-test)

Owner's first click-test found four defects; all fixed and screenshot-verified:
- **"down" hosts:** `Config.Target` appended the default port to addresses
  that already carry one (`ip:5999:5999`). Embedded port now wins; regression
  test added.
- **Empty at startup:** the hosts view never refreshed until the button was
  pressed; `content()` now starts the initial check.
- **No way back:** Esc did nothing at the top level. Esc now backs out one
  level: logs → tabs → no host selected.
- **Stale logs across hosts:** switching host now closes open log streams and
  resets the unit/container views.
- **Owner request — persistent hosts sidebar:** window is now an HSplit:
  hosts table always visible on the left, right pane shows stats + tabs/logs
  for the selected host (or a "select a host" hint). `test-suit make desktop`
  path bug fixed too (`../../s9s-desktop` → module Makefile).

## Gotchas (verified; do not re-break)

- **Startup query delay.** `bubbletea v1.3.4` calls
  `lipgloss.HasDarkBackground()` from `tea_init.go` at start-up, which sends
  `OSC 11` and waits. A terminal that answers (any normal one) paints
  instantly; one that does not costs a ~5 second pause before the first
  frame. This is library behaviour — do not delete styles to "fix" it, and
  note `tools/ptycheck.py` supplies the answering side.
- **Narrow terminals must clip, not wrap.** Header and footer lines are cut
  to `m.width` with `clip()` before styling. Without that, a 24-column
  terminal wraps the header onto a second row and the layout spills past the
  bottom.
- **Nothing may be drawn before `WindowSizeMsg`.** `width`/`height` are 0
  until then; `layout()` returns an empty string instead of emitting
  negative sizes.
- **`NO_COLOR=1` turns the UI colourless.** lipgloss honours it, and this
  dev shell exports it. `tools/ptycheck.py` clears it for the child, which is
  why the colour checks can pass here. If a terminal shows no colour, look at
  that variable before touching `styles.go`.
- **bubbletea repaints incrementally.** After the first paint it rewrites only
  changed lines, terminated by bare `\n` and positioned with `ESC[r;cH`. So
  `tools/ptycheck.py` keeps a virtual screen instead of grepping raw bytes;
  a raw-bytes assertion reads stale frames.
- **`textinput` ignores keys until `Focus()` returns its command.** Typing did
  nothing in the first test run because the input was set visible but never
  focused: `startFilter()` must run `Focus()`, and `Update` must run the
  command it returns.
- **bubbletea may batch several runes into one `KeyMsg`** (fast typing, or a
  paste). A batched key matches no binding and is ignored, so nothing
  navigates by accident — but a pasted `/text` will not open the filter.
  Pasting is out of scope for v1; typed keys arrive one at a time.
- **`systemctl show` exits 0 even for units that do not exist** and simply
  omits `FragmentPath`. Only `systemctl cat` fails for them (exit 1, "No
  files found for <unit>."). Treating `cat`'s exit code as a hard error was
  wrong: it is the normal state of a `not-found` unit.
- **Property values can contain `=`** (`ExecStart=...argv[]=...`). Split
  `systemctl show` lines on the *first* `=` only.
- **`MESSAGE: null` decodes "successfully" into an empty string.** Without an
  explicit null check it renders a blank log line. Entries without a usable
  message are skipped on purpose.
- **`pgrep -af journalctl` matches the test harness's own shell.** Process
  checks use `pgrep -x journalctl`, or a PID file written by the fake.
- **A fake stream must be slower than the assertion window.** The first
  restart test failed because the fake finished all five lines before the
  screen was read; it now sleeps between lines.
- **A test fake must not call other binaries.** The fake `systemctl` used
  `cat` inside a `PATH` that contained only the fake directory, so the app got
  "cat: not found" instead of units. It uses `printf` now.
- **Counting ".service" rows is wrong at narrow widths** — the name column is
  truncated with `…`. Layout checks count non-empty rows instead.
- **Every table row must be exactly `m.width`.** A one-cell overflow wraps and
  pushes the footer off screen. `TestRowsFitAnyWidth` locks this down for
  6..200 columns; the footer drops hints (never `quit`) instead of
  truncating.
- **buf refuses a subdirectory of a module as input.** With `buf.yaml` at the
  module root, `buf generate proto` fails ("contained by module"); the fix is
  `buf.yaml` inside `proto/` so the input *is* the module. Otherwise
  `paths=source_relative` nests output as `gen/proto/proto/`.
- **Docker v28 renamed fields:** `BlkioStats.IoServiceBytesRecursive` (was
  `IOServiceBytesRecursive`), `CPUStats.SystemUsage` (json `system_cpu_usage`),
  `ContainerInspect` returns `container.InspectResponse` **by value**, and
  `ContainerStats(ctx, id, stream bool)` returns a `StatsResponseReader` with a
  JSON `Body` — there is no channel-based stats API in any SDK version.
- **Docker log streams are framed only for non-TTY containers.** TTY containers
  emit raw bytes; reading them as 8-byte frames corrupts every line. Inspect
  `Config.Tty` before streaming.
- **`defer cancel()` on a streaming call kills the stream at return.** Timeout
  contexts belong on unary calls only; streams keep a cancel for `CloseSend`.

## Open questions (resolve at the milestone where they bite)

1. ~~While the unit-file or log view is open, should the 2s list refresh keep
   running?~~ Decided 2026-11-24: it keeps running. The list is simply not
   drawn, so returning to it shows fresh data. Revisit only if a fetch during
   log streaming proves to cost anything worth saving.
2. ~~Milestone 2: confirm the JSON field names.~~ Resolved 2026-11-24: the
   fields are exactly `unit`, `load`, `active`, `sub`, `description`; the
   command exits 0 even when units are `not-found` (19 of 177 here).
3. ~~Milestone 5: lines without a `MESSAGE`?~~ Decided 2026-11-24: skipped.
   They are journal metadata, not log output.
4. ~~Milestone 5: timestamp toggle?~~ Decided 2026-11-24: fixed `HH:MM:SS`,
   as the spec says. A missing/unparsable timestamp shows `??:??:??`.
5. ~~`internal/` blocks the planned modules.~~ **Done 2026-12-09 (M8):**
   shared packages moved to `s9s-core/pkg/...`; a separate consumer module
   imported and ran them successfully. Agent and desktop stay separate modules.
6. **Auth handshake is design-only.** `VerifyAuthMetadata` checks a public key
   against the authorized list, but no gRPC interceptor performs the
   challenge-response yet, and `ParseAuthorizedKeysFile` is a placeholder that
   returns an empty list (fails closed). A TOML parser dependency needs owner
   approval first. Agent milestone.
7. ~~Podman live check.~~ **Resolved 2026-12-09: full PASS against real
   Podman 5.7.** With the exited `s9s-hello` container (from the local
   `quay.io/podman/hello` image): `ListContainers` mapped state Exited,
   `GetContainer` returned inspect JSON (6473 bytes), `StreamContainerLogs`
   tailed 5 lines with parsed timestamps and ended cleanly, one-shot
   `GetContainerStats` returned zeros for the exited container with the
   host-CPU fallback (16) as designed. Test: `internal/docker/live_test.go`,
   read-only, skips unless `S9S_PODMAN_LIVE=1`. The `s9s-hello` container is
   kept as a fixture for future live checks (`podman rm s9s-hello` removes it).

## Journal traps — now proven

All six spec traps are covered by tests (2026-11-24):

- `MESSAGE` may be a string **or** an array of byte values — `decodeMessage`
  handles both; the pty check proves an array line renders ("hi").
- `__REALTIME_TIMESTAMP` is a **string of microseconds** — parsed with
  `ParseInt` then `time.Unix`; a bad value shows `??:??:??`, not a fake time.
- `PRIORITY` is a **string**; 0-3 red, 4 yellow, 7 dim, else normal — the
  exact RGB codes were seen on screen for all four bands.
- journalctl's own colouring is never used.
- The buffer is capped at 5000 (dropped in 501-line blocks so the copy is not
  paid per line); a 6000-line burst on screen kept the newest and lost the
  oldest.
- `journalctl -f` dies on `esc`, on `q`, on `ctrl+c`, and on `SIGKILL` of s9s
  (`SysProcAttr.Pdeathsig`); no zombies, no orphans.

## Change log

| Date | Change |
| --- | --- |
| 2026-12-17 | **M13.1 approved; desktop fixes + log view improvements.** Sidebar blank-pane bug fixed (real-widget `fixedWidth` replacing bare CanvasObject wrapper); units view simplified (Name/Status/Description columns, `.service`/`.socket`/`.timer`-only filter, native sticky headers); tab/host-switch crash fixed (nil-ticker race); slog logging added; newest-at-top log streaming for both systemd and Docker logs; auto-named export to `~/logs/` with "Open Directory" button; container logs now use container name (not ID). All committed (`b996a7f`→`e0263ac`) and pushed. M13.1 approved by owner. |
| 2026-12-17 | **Sidebar overlap fix (branch `fix/sidebar-fixed-width`):** HSplit replaced with Border + constant 360px sidebar (`fixedWidth`, no drag divider); hosts table slimmed to Host/Status/Info so it fits the pane; units Description column 400→320 so the units table fits the right pane. An earlier HSplit-pinning attempt (fraction-based MinSize) caused a runaway window resize and was fully reverted. Awaiting owner screenshot verification. |
| 2026-12-15 | **M13.1 review fixes:** embedded-port Target bug ("down" hosts), initial refresh at startup, Esc back-navigation, host-switch closes stale logs, persistent left hosts sidebar (owner request), test-suit `make desktop` path fix. Screenshot-verified: sidebar shows 2 healthy VMs at startup with live stats/units on the right. Gates green 4 modules. |
| 2026-12-15 | **Milestone 13.1 delivered: test-suit VM infra live.** Fixed 6 script bugs (jars dir in loops, non-idempotent create, docker-ce repo, missing spam containers, sed &/indent, grep -z IPs); base image downloaded, JARs built in Podman JDK container, libvirt net s9s-test + 2 VMs created/provisioned; agents installed as systemd services (config ownership fix); desktop + signed-RPC verified against real remote systemd/Docker workloads; .gitignore covers JAR/class artifacts. Not committed yet. |
| 2026-12-14 | **Milestone 13 committed** — Desktop container views on Fyne v2.8.4: host sidebar (hosts table with health/status) + top stats bar (CPU%/RAM%/Disk GB/Net MB/s auto-refresh 3s via /proc), two tabs **systemd Logs** / **Docker Logs** each with filterable table (counts + state colors: running=green, paused=yellow, exited/dead=dim, restarting=yellow) and live log streaming (Follow/Stop, Pause/Resume, priority colors OUT=default/ERR=red, Export to file). Click host → refresh stats + tabs; click unit/container → live logs; `Esc` back; `F5` refresh. Added: `containers_service.go` (gRPC wrapper for List/Get/Logs/Stats/Control), `containers_view.go` (container table), `container_logs_view.go` (streaming logs), `host_service.go` extended with host stats; updated `main.go` with HSplit + tabs + stats ticker; proto `HostInfo` extended with 7 resource fields (CPU%, memory%, disk total/used/free, net RX/TX bytes/sec); agent `host_service.go` implements all 7 collectors via /proc. All gates green (gofmt/vet/build/test); E2E verified with real agent on 127.0.0.1:15999; screenshot captured. |
| 2026-12-14 | **Milestone 12 committed** — Desktop systemd views on Fyne v2.8.4: three-pane layout (hosts sidebar | unit list | unit file / live logs), unit table with filter + counts (total/running/failed) + state colors (running=green, failed=red, activating=yellow, other=dim), live log streaming with Follow/Stop, Pause/Resume, priority colors (0-3=red, 4=yellow, 7=dim, else=default), Export logs to file; read-only per spec (no control buttons). Navigation: click host → units, click unit → unit file, `l`/logs tab → live logs, `Esc` back, `F5` refresh. Added `units_service.go` (gRPC wrapper), `units_view.go`, `unitfile_view.go`, `logs_view.go`; wired in `main.go` state machine; `ui.go` host table selection callback; `hosts_service.go` `ClientForHost`/`HostRef` helpers. All gates green (gofmt/vet/build/test); E2E verified with real agent on 127.0.0.1:15999; screenshot captured. |
| 2026-12-12 | **Desktop GUI switched Wails → Fyne v2.8.4 (owner decision: no HTML/CSS/JS).** Wails entrypoint + `frontend/` removed; new Fyne `main.go`/`ui.go` + `uptime.go` (host table with healthy/down colours, error in hostname cell, refresh button + F5, config banner); `HostStatus` JSON tags dropped; Makefile simplified (build/run/test/fmt/vet/clean, no bindings); `go.mod` now pins `fyne.io/fyne/v2@v2.8.4`. Gates: build/vet/test/gofmt green (tests need `CGO_LDFLAGS=-L$HOME/lib` until `libxxf86vm-dev` is installed). Spec, status, root README, contributing updated. Not committed yet. |
| 2026-12-09 | M7 approved by owner; Podman socket enabled. Added opt-in read-only live test `internal/docker/live_test.go` (skips unless `S9S_PODMAN_LIVE=1`); suite still green. Owner ran it: **PASS** (list only, 0 containers). |
| 2026-12-09 | v2 spec review answers recorded: TLS **later** with reserved config fields (`[agent.tls]`, per-host `ca_file`); Wails **v2.17.2 fallback approved** if v3.1.0 blocks M11; dev-header install command handed to owner (`sudo apt install libwebkit2gtk-4.1-dev libgtk-3-dev`; gcc/pkg-config/make/build-essential verified present). Spec still awaits overall approval. |
| 2026-12-12 | **Milestone 11 delivered: s9s-desktop skeleton.** New module (config/hosts_service/main + plain frontend + committed bindings + Makefile + README); purego build; hosts view screenshot-verified (healthy + down + missing-config states); core nil-submessage panic fixed; go.work/root Makefile include desktop. Not committed yet. |
| 2026-12-12 | **Milestone 10 delivered: agent containers + controls.** `docker_service.go` (list/inspect/log stream/stats stream/ControlContainer), ControlUnit implemented, confirm enforcement, docker streams in shutdown, converters, 4 new tests + M9 unimplemented-test replaced; live-verified full container lifecycle on Podman via signed RPCs. Not committed yet. |
| 2026-12-10 | **Milestone 9 delivered: s9s-agent.** New module (config/server/systemd_service/host_service/convert/main + Makefile + example config + README); per-request signing in pkg/auth + pkg/grpc (`NewClientWithToken`); `ParseAuthorizedKeysFile` implemented; keygen auth-config aligned to agent format; bufconn auth tests (positive + 4 negative); live-verified against real systemd (228 services) with clean SIGTERM shutdown and zero process leftovers. |
| 2026-12-09 | **Milestone 8 delivered: core public API.** `internal/{types,auth,grpc,systemd,docker}` → `pkg/`; all imports updated; `internal/` removed; grpc client defaults to explicit plaintext credentials (fixes newer-grpc rejection, found by the external consumer proof); new regression test; README updated; consumer module proved external import then removed. |
| 2026-12-09 | **v2 spec approved by owner.** M8 queued, not started (owner break). GUI dev headers installed and verified just before approval. |
| 2026-12-09 | Owner installed the GUI dev headers: `libgtk-3-dev 3.24.52` + `libwebkit2gtk-4.1-dev 2.52.6` verified via dpkg and pkg-config. All Wails build dependencies now present on this machine. |
| 2026-12-09 | **v2 spec drafted** as Part 2 of `docs/prompt.md`, awaiting owner approval. Owner chose Wails v3.1.0 (over v2.17.2). Verified facts: v3.1.0 needs Go 1.26+ (have 1.26.8), webkit2gtk-4.1 runtime present, Node 24 present, GTK/webkit dev headers absent; BurntSushi/toml v1.6.0 available. Milestones 8–14 proposed; no code written. |
| 2026-12-09 | **Podman fully verified live.** Created exited `s9s-hello` fixture container from the local hello image; live test PASS: list, inspect, 5-line log tail with timestamps, one-shot stats (zeros + host-CPU fallback, correct for an exited container). Open question 7 closed. |
| 2026-12-09 | **Milestone 7 delivered: s9s-core repaired.** Proto `go_package` fixed + regenerated via local buf plugins (gateway dropped, `buf.yaml` moved into `proto/`); gRPC client wired to `pb` package; stream interfaces moved to `types`; `GRPCAddress` port bug fixed; systemd log stream implemented (v1 decoder port, process hygiene, priority/time filters); Docker SDK upgraded to v28.5.2 and client rewritten (framed+TTY logs, JSON stats stream, Podman socket detection); auth private-key leak removed; keygen fixed; 5 test files added incl. real journal fixture; docs consolidated to one tracker/one spec (duplicates deleted, links fixed). |
| 2026-11-24 | Added `.opencode/skills/careful-engineering/SKILL.md` (adapted for this project), `contributing.md`, `status.md`. No code written. |
| 2026-11-24 | Skill moved to `.opencode/skills/` (now auto-loads). Project, module and binary renamed `svctui` → `s9s` in all docs, including the spec's "Working name" line. |
| 2026-11-25 | **Milestone 6 delivered, v1 complete.** `README.md` added; `WxH` readout removed from the footer; log view reports why a stream died and hints at journal group permissions; `r` relabelled `restart log`; tests for banners, hints, log layout height; new pty checks for a missing `journalctl`, a permission failure and the footer label. |
| 2026-11-24 | **Milestone 5 delivered.** `logs.go` (stream, decoder, goroutine reading, `waitForLogs` chain), log pane state + keys + `quit()` in `model.go`, `l`/`f`/`r` bindings in `keys.go`, log view/header/colors in `views.go`+`styles.go`, `systemctlError` → `execError` for both tools. `tools/ptycheck.py` gained a fake journalctl (finite, streaming, 6000-line burst) plus a real-journal check and process-death checks. |
| 2026-11-24 | **Milestone 4 delivered.** `fetchUnit`/`parseShow` in `services.go`, unit pane state + `unitKeys`/scrolling in `model.go`, `enter`/`esc` bindings and per-view hint lists in `keys.go`, properties block, wrapped file viewport, unit header and error body in `views.go`. Tests for parsing, widths, heights, scrolling and stale results; pty checks against the real unit files. Footer hint order changed so `esc back` survives narrow terminals. |
| 2026-11-24 | **Milestone 3 delivered.** Filter: `bubbles/textinput` in `model.go`, `/` and `esc` bindings in `keys.go`, filter-aware `visible()` list used by the table and cursor, filter footer and match message in `views.go`. Added `github.com/atotto/clipboard` as an indirect dependency of `bubbles/textinput` (via `go mod tidy`). Tests: filter matching, esc/enter, typing never navigates, filter survives refresh; pty checks for the whole typing flow. |
| 2026-11-24 | **Milestone 2 delivered.** Added `services.go` (fetch + decode + readable errors) and tests (`services_test.go`, `model_test.go`, `views_test.go`, `styles_test.go`); rewrote `model.go`/`views.go`/`keys.go`/`styles.go` for the table. Fixed a footer overflow at narrow widths found by the new width test. `tools/ptycheck.py` now keeps a virtual screen and checks counts, keys, refresh, colours and the error state. |
| 2026-11-24 | **Milestone 1 delivered.** Added `go.mod`/`go.sum` (deps pinned, toolchain go1.23.0), `main.go`, `model.go`, `keys.go`, `styles.go`, `views.go`. Added `tools/ptycheck.py` (pty-based screen checks). Verified: gofmt/vet clean, build ok, all pty checks green. |