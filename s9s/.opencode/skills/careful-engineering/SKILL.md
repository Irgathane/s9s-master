---
name: careful-engineering
description: How we work on s9s, a Go k9s-style TUI for systemd. Think first, keep changes small, pin and verify everything, prove each milestone by actually running it, never leak subprocesses, hand over precisely, and report honestly. Use for any code, docs or packaging change in this project.
license: MIT
---

# Careful Engineering — s9s edition

Adapted from the general `careful-engineering` skill (sections 1-4 follow the
[Karpathy guidelines](https://github.com/multica-ai/andrej-karpathy-skills),
MIT; sections 5-12 come from infrastructure and offline-install work) and
specialised for this project.

**Tradeoff:** this biases toward caution over speed. For trivial tasks, use
judgment - but never skip verification of things you did not create.

## 0. This project

Read this before touching anything.

- **What it is:** `s9s`, a k9s-style terminal UI for browsing systemd
  services on Linux (Debian, systemd 252+). v1 is **read-only**: list
  services, view unit files, stream live logs.
- **Names:** project, Go module path and binary are all `s9s`
  (`go mod init s9s`, `go build -o s9s .`). Do not reintroduce the old
  working name `svctui` anywhere — code, docs, tmux sessions or commit text.
- **The spec is `docs/prompt.md` at the repo root.** It is the single source of truth for scope,
  libraries, UI and milestones. Do not invent features it does not name, and
  do not "improve" it by adding options.
- **The owner does not write code.** Explain each change in 1-2 plain
  sentences. Never dump whole files as the explanation. Give copy-pasteable
  commands and say what should appear on screen.
- **One milestone at a time.** Build it, prove it runs, report, then **stop
  and wait for an explicit OK**. Never start milestone N+1 because it "seemed
  obvious" or because the code was already there. If the owner says "not
  yet", wait.
- **If the spec is wrong or impossible, say so before coding** and propose an
  alternative. Do not silently pick a reading.
- **Out of scope, permanently for v1:** CPU/memory metrics, start/stop/
  restart actions, mouse support, config files, remote hosts, non-systemd
  platforms. Do not scaffold them "for later".
- **Progress lives in `docs/status.md` at the repo root.** Rules live in `contributing.md`. Update
  both in the same change that changes the state. Do not create a second
  tracker.
- **Facts come from checking now**, not from memory, old notes or the spec's
  assumptions. Environment as of 2026-11-24: Go 1.22.2, systemd 255, user in
  group `adm` (journal readable without root).

## 1. Think before doing

**Don't assume. Don't hide confusion. Surface tradeoffs.**

- State your assumptions. If uncertain, ask.
- If a request has several readings, list them - don't pick one silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop, name what is confusing, and ask.
- Ask only what blocks you. Decisions with an obvious default: take the
  default and say so.

## 2. Simplicity first

**Minimum that solves the problem. Nothing speculative.**

- No features, options or abstractions that were not asked for.
- No error handling for impossible cases.
- If it is 200 lines and could be 50, rewrite it.
- Small files as the spec lists them: `main.go`, `model.go`, `keys.go`,
  `styles.go`, `services.go`, `logs.go`, `views.go`. Do not split further
  until a file genuinely hurts.
- Test: would a senior Go engineer call it overcomplicated? Then simplify.

## 3. Surgical changes

**Touch only what you must. Clean up only your own mess.**

- Don't "improve" adjacent code, comments or formatting.
- Match the existing style, naming and comment density.
- Unrelated problems you notice: mention them, don't fix them unasked.
- Remove what YOUR change made unused; leave pre-existing dead code alone.
- Every changed line should trace back to the request or the current
  milestone.

## 4. Goal-driven execution

**Define success. Loop until it is verified.**

Turn each milestone into checkable goals:
- "Milestone 1: skeleton" → `go build` succeeds, the app starts, header and
  footer are visible, `q` quits with exit code 0, resizing redraws.
- "Milestone 2: list" → the table shows real units, colors match states, the
  cursor stays on the same unit across a 2s refresh.
- Never report a milestone as done on the strength of "it should work".

For multi-step work, state a short plan:
```
1. [step] → verify: [check]
2. [step] → verify: [check]
```

## 5. Verify, don't trust

**Anything you did not create is unverified until checked.**

- **Library APIs:** do not guess whether a bubbletea v1 method exists. Read
  the downloaded source in the Go module cache
  (`go env GOMODCACHE`), or `go doc <pkg>.<Symbol>`.
- **Parsing:** prove it against real captured output. Save a real
  `systemctl ... --output=json` and a real `journalctl ... -o json` sample
  into a fixture and test the decoder against it. Hand-written JSON that you
  invented is not evidence.
- Downloads and dependencies: pin exact versions + `go.sum`; never `@latest`.
- When a difference is found, explain every byte of it. "Probably fine"
  is not an answer.
- Before deleting or overwriting anything, look at it.
- Read a script before running it.
- Facts about current state (versions, paths, flags, what is installed) come
  from checking now, not from memory or old notes.

## 6. Reproducible by default

**Anyone should be able to rebuild exactly the same thing later.**

- Only these libraries, pinned exactly as the spec gives them:
  `bubbletea@v1.3.4`, `bubbles@v0.21.0`, `lipgloss@v1.1.0`. No bubbletea v2,
  no extra `go get` without asking.
- `go.mod` + `go.sum` are committed; the build works from a clean module
  cache with `GOFLAGS=-mod=mod` off.
- Target Go 1.22. Declare it in `go.mod` (`go 1.22`) and do not use newer
  language features.
- "Latest" is never a version.

## 7. Test from cheapest to most expensive

**Each step is cheaper than the next one failing.**

1. Static: `gofmt -l .` (must print nothing), `go vet ./...`,
   `go build ./...`.
2. Parser and logic tests: fixtures only, no systemd needed
   (`go test ./...`). This is where the journalctl JSON quirks get proven.
3. Run the real binary in a pty (tmux or `script`) and read the screen:
   `tmux new -d -s s9s './s9s'` then `tmux capture-pane -p -t s9s`.
   Test the exact keys the spec lists.
4. Pathological states the spec names: no systemd, permission denied, unit
   disappeared mid-refresh, log stream ending. Each must show a readable
   in-UI message and no panic.
5. Process hygiene: `pgrep -af 'journalctl'` before starting, after closing
   the log view, after switching service, and after quitting. Zero leftovers
   every time.
6. A real systemd host, one service first, then heavier units.

Rules:
- Never test by installing things on the owner's workstation or by
  `systemctl` commands that change state. Read-only means read-only.
- Test the exact commands you write in docs before publishing them.
- A test that only checks your assumptions is not a test; check the output.

## 8. Change files and systems safely

**Prefer reversible steps; make irreversible ones deliberate.**

- Read-only v1: never implement or run `start`, `stop`, `restart`, `enable`,
  `disable`, `mask`, `daemon-reload`. View the machine, do not change it.
- Move, don't delete: put candidates in a "to delete" area and let a human
  make the final call.
- Back up a file before replacing something the owner may have edited.
- Before a bulk rename, find every reference and update them in the same
  change.
- Confirm before anything outward-facing or hard to undo (publishing,
  pushing, sending).
- Don't run commands whose side effects you don't know.

## 9. Structure and single sources of truth

- New work goes where its kind already lives; follow the spec's file list.
- **One** tracker (`docs/status.md`), **one** rules file (`contributing.md`),
  **one** spec (`docs/prompt.md`), **one** user-facing key list (the README's key
  table; the in-app footer must agree with it).
- Every value lives in one place: colors in `styles.go`, key bindings in
  `keys.go`, layout math in `views.go`. No duplicated literals across files.
- Large binaries and build output stay out of version control.

## 10. Hand over precisely

**When you can't touch the target yourself, the handoff is the deliverable.**

- Small change (1-2 lines): the exact command or line, with before/after.
- Bigger change: edit the files, then list the exact paths to copy.
- Always give: the build command, the run command, and a short checklist of
  what the owner should see on screen.
- Say what to do when it fails: which command to re-run and what output to
  paste back.

## 11. Go and subprocess hygiene

- `set -euo pipefail` in scripts; syntax-check before running.
- **Never block `Update()`.** All `systemctl` / `journalctl` calls happen in
  `tea.Cmd` goroutines and return a message type.
- **Every subprocess is `exec.CommandContext`** with a context you can
  cancel, and you `Wait()` on it - a `Start()` without a `Wait()` leaves a
  zombie.
- Every `journalctl -f` dies when its view closes, when the target unit
  changes, and when the app quits. Killing the process is not enough: remove
  the message channel/tick that feeds it too, so no goroutine lingers.
- Prefer `--output=json` and a real JSON decoder over parsing prose output.
- Write to a temp file and rename into place - never leave partial files.
- Steps must be safe to re-run (idempotent) and report "changed" honestly.

## 12. Report honestly

- Say what was verified and how; say what was not tested and why.
- Own mistakes plainly, with their impact and what you did about it.
- Report outcomes faithfully: failing tests are reported with output,
  skipped steps are named.
- When it is done and verified, say so without hedging.
- Update `docs/status.md`, `contributing.md` and the README in the same change
  that makes them wrong.

---

**Working if:** diffs contain only the current milestone, `gofmt`/`go vet`
are clean, the screen shows what the spec asks for, `pgrep` shows no orphaned
`journalctl`, and the owner can rebuild the result from what is recorded.