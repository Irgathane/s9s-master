# Contributing to s9s

`s9s` is a k9s-style terminal UI for browsing systemd services on Linux.
v1 is read-only: list services, view a unit file, stream live logs.

This file says **how we work**. The specification is [`docs/prompt.md`](docs/prompt.md).
Current progress is in [`docs/status.md`](docs/status.md). Where they disagree,
the spec wins and someone must fix the other two.

---

## 1. Who does what

The owner has no programming experience. The assistant writes all code.

| Who | Does |
| --- | --- |
| Owner | States the goal, approves or rejects each milestone, runs the build, pastes errors or screen contents back |
| Assistant | Plans, writes code, tests, reports, updates `docs/status.md`, and stops at milestone boundaries |

Nothing is assumed about the owner's machine beyond: Linux, systemd 252+,
Go 1.22+.

## 2. Rules of engagement

1. **One milestone at a time.** Deliver it, prove it runs, then **stop**.
   Start the next one only after an explicit OK.
2. **Every milestone compiles and runs.** If it does not build, it is not
   delivered.
3. **If the spec is wrong or impossible, say so before coding** and propose
   an alternative.
4. **If an error is pasted, fix it before adding anything new.**
5. **Explain changes in 1-2 plain sentences each.** No whole-file code dumps.
6. **Never expand scope silently.** Out-of-scope work is listed in §9.
7. **Do not scaffold future milestones.** Milestone 1 is a skeleton, not a
   half-built list screen.

## 3. Where things are

```
docs/prompt.md                   the v1 spec (source of truth for TUI scope and UI)
docs/status.md                   the one progress tracker for the whole project
contributing.md                  this file
s9s/                             the v1 TUI (layout below is relative to s9s/)
s9s-core/                        shared v2 module: proto, gRPC, auth, local clients
s9s-agent/                       gRPC agent for VMs (systemd + containers)
s9s-desktop/                     Fyne GUI (pure Go, no frontend files)
.opencode/skills/careful-engineering/
                                 how the work is carried out (internal)
go.mod, go.sum                   module s9s + pinned dependencies
main.go                          program entry, tea.Program setup
model.go                         the single Model struct, Init/Update/View
keys.go                          key bindings and the footer help text
styles.go                        colors and lipgloss styles
services.go                      systemctl calls, JSON decoding, refresh tick
logs.go                          journalctl streaming, buffer, process lifetime
views.go                         list / unit-file / log layouts
*_test.go                        unit tests: one file per source file
tools/ptycheck.py                drives the TUI in a pty and checks the screen
README.md                        user-facing: what it does, how to run it, key list
Makefile                         build/test/ptycheck targets (root Makefile calls these)
```

Rules:
- One job per file. If a file needs a second name, it belongs somewhere else.
- Every value has one home: colors in `styles.go`, keys in `keys.go`, layout
  math in `views.go`, commands in `services.go`/`logs.go`.
- Do not add files to the layout without saying why.

## 4. Build, run, test

```sh
go version                 # must be 1.22 or newer
go mod init s9s            # once, in Milestone 1 — module path is s9s
go mod download            # fetch the pinned modules
go build -o s9s .          # build
./s9s                      # run in a real terminal
```

Quality gates, all must be clean before a milestone is delivered:

```sh
gofmt -l .                 # prints nothing
go vet ./...               # prints nothing
go build ./...             # succeeds
go test ./...              # passes (once tests exist)
```

Reading the screen without a human: `tools/ptycheck.py` runs the binary in a
pseudo-terminal, answers the terminal capability queries bubbletea makes at
startup, keeps a virtual screen, and checks what is really displayed: layout
at several sizes, navigation keys, cursor survival across a refresh, colours,
the missing-systemctl error state and exit codes.

```sh
go build -o s9s . && ./tools/ptycheck.py   # exits non-zero on any failure
```

`tmux` works too, but is not installed on this machine. If you install it:
`tmux new -d -s s9s './s9s'`, `tmux capture-pane -p -t s9s`,
`tmux kill-session -t s9s`.

Screen checks for the log view use a fake `journalctl` (see
`tools/ptycheck.py`) so byte-array messages, every priority and a dying stream
can be produced on demand. Process hygiene is checked around every log exit:

```sh
pgrep -af journalctl       # must show no s9s-owned stream
```

Dependencies are pinned exactly and only these are allowed:

```sh
go get github.com/charmbracelet/bubbletea@v1.3.4
go get github.com/charmbracelet/bubbles@v0.21.0
go get github.com/charmbracelet/lipgloss@v1.1.0
```

No bubbletea v2 APIs, no dbus libraries, no extra modules without asking
first. If unsure an API exists, read the source in `$(go env GOMODCACHE)`
or `go doc`.

## 5. Code standards

- **Elm architecture:** one `Model` struct, `Init`, `Update` with a type
  switch, `View`. No global mutable state beyond what the model holds.
- **`Update()` never blocks.** Any command runs inside a `tea.Cmd` and
  returns a message.
- **Every subprocess uses `exec.CommandContext`** and is `Wait()`ed. A
  `journalctl -f` is killed when the log view closes, when the watched unit
  changes, and when the app quits — and the feeding goroutine/tick goes with
  it. No orphans, no zombies. `quit()` is the only quit path, precisely so the
  stream cannot be forgotten; `SysProcAttr.Pdeathsig` covers a killed s9s.
- **Handle `tea.WindowSizeMsg`.** The layout must adapt; nothing may assume
  80x24.
- **A key and its footer hint are added together.** Each view has its own
  hint list in `keys.go`; the order is the drop order for narrow terminals,
  so the escape hatch (`q`, `esc back`) always comes last in the list.
- **While the filter input is focused, every letter is text.** No key other
  than `esc`, `enter` and `ctrl+c` may act. A future feature that binds a
  printable key must check `m.filtering` first.
- **Failures are in-UI text, never a panic:** missing systemd, permission
  denied (hint at `systemd-journal`/`adm` group or root), unit gone, stream
  ended.
- Match the surrounding style. `gofmt` decides formatting; do not argue
  with it.
- Comments explain *why*, not *what*. Short and few.

## 6. How a delivery is reported

Each milestone report contains, in this order:

1. **What changed** — 1-2 plain sentences per file touched.
2. **What to run** — the exact build and run commands.
3. **What you should see** — a short on-screen checklist.
4. **What was verified** — which checks in §4 were run, and their result.
5. **What was not verified** — and why.
6. **Next step** — named but not started.

Then stop. `docs/status.md` is updated in the same delivery.

## 7. If something breaks

Paste the exact command and the full error text, plus the milestone it came
from. The assistant reproduces it, fixes it, re-runs the §4 gates, and only
then continues. Do not add features while a known error is open.

## 8. Docs to update in the same change

| Changed | Update |
| --- | --- |
| Any milestone state | `docs/status.md` (state, evidence, next step) |
| Keys or footer text | `README.md` key table **and** the in-app footer |
| File layout | §3 here |
| Process rules | this file, and `.opencode/skills/careful-engineering/SKILL.md` if the method changed |

## 9. Out of scope for v1 — do not build or scaffold

CPU/memory metrics · start/stop/restart actions · mouse support · config
files · remote hosts · non-systemd platforms.

## 10. Checklists

**Before starting a milestone**
- [ ] The previous milestone is approved
- [ ] `docs/status.md` says what state we are in
- [ ] The spec section for this milestone has been re-read

**Before declaring a milestone done**
- [ ] `gofmt -l .`, `go vet ./...`, `go build ./...` clean
- [ ] Ran the real binary and checked the screen against the spec
- [ ] `pgrep -af journalctl` clean, if logs were involved
- [ ] Error states exercised, no panic
- [ ] `docs/status.md` updated with evidence
- [ ] Report written in the §6 format, and work stopped

**Before handing over for approval**
- [ ] Only files in the current milestone changed
- [ ] Nothing from §9 was added
- [ ] Commands in the report were actually run