# s9s

A k9s-style terminal UI for systemd services — browse the units on a machine,
read a unit's file, and follow its live logs.

**Read-only, by design.** s9s never starts, stops, restarts or enables
anything. It only runs `systemctl` and `journalctl` and shows what they say.

## Requirements

| | |
| --- | --- |
| OS | Linux with systemd 252 or newer (tested on systemd 255) |
| Build | Go 1.22 or newer. The pinned libraries declare Go 1.23, and the Go tool downloads that toolchain by itself on the first build |
| Terminal | Any UTF-8 terminal, 40×10 minimum, 100×30 comfortable |
| Logs | A user in `systemd-journal` or `adm`, or root, to read the journal |

## Build and run

```sh
go build -o s9s .
./s9s
```

## The screen

Three views share one layout: a header with the app name and the unit counts,
a body, and a footer that always lists the keys that work right now.

| View | Opened with | Header shows |
| --- | --- | --- |
| Service list | start-up | `s9s · 177 services · 32 running · 0 failed` |
| Unit file | `enter` on a unit | `s9s · unit file · cron.service` |
| Live logs | `l` on a unit | `s9s · logs · cron.service` (adds `· paused` / `· ended`) |

## Keys

### Service list

| Key | Does |
| --- | --- |
| `↑` / `k` | move up |
| `↓` / `j` | move down |
| `g` / `G` | first / last unit |
| `pgup` / `pgdn` | page up / down |
| `enter` | open the unit file view |
| `l` | open the live log view |
| `/` | filter by name or description |
| `esc` | clear the filter |
| `q` / `ctrl+c` | quit |

The list refreshes every 2 seconds and keeps the cursor on the same unit.
Narrow terminals drop columns (LOAD, then SUB, then ACTIVE) instead of
squeezing them.

### Filter box

| Key | Does |
| --- | --- |
| any letter | typed into the box — nothing navigates |
| `enter` | keep the filter, back to the list |
| `esc` | clear the filter and close the box |
| `ctrl+c` | quit |

### Unit file view

| Key | Does |
| --- | --- |
| `↑` / `k`, `↓` / `j` | scroll one line |
| `pgup` / `pgdn` | scroll a page |
| `g` / `G` | top / bottom |
| `esc` | back to the list |
| `q` / `ctrl+c` | quit |

Shows six properties (Description, LoadState, ActiveState, SubState, MainPID,
FragmentPath) and the output of `systemctl cat`, wrapped to the window.

### Live logs

| Key | Does |
| --- | --- |
| `↑` / `k`, `↓` / `j` | scroll one line (this pauses follow) |
| `pgup` / `pgdn` | scroll a page |
| `g` / `G` | oldest line / newest line |
| `f` | resume follow |
| `r` | restart the **log stream** (not the service) |
| `esc` | back to the list — the stream is stopped |
| `q` / `ctrl+c` | quit — the stream is stopped |

Each line is `HH:MM:SS message`, coloured by journal priority: errors red,
warnings yellow, debug dim, everything else normal. The scrollback keeps the
newest 5000 lines. Follow mode is on by default; scrolling up pauses it, and
`f`, `G` or scrolling back to the bottom resumes it.

## Notes

- **Read-only.** There are no start/stop/restart actions in this version, and
  no plans to add them here.
- **Colours** come from lipgloss. They honour `NO_COLOR`, so `NO_COLOR=1 ./s9s`
  gives you a plain, colourless UI on purpose.
- **Permissions.** If `journalctl` cannot read the journal, the log view says
  so and tells you which group to join. `groups | grep -E 'systemd-journal|adm'`
  is the quick check.
- **Startup pause.** On a real terminal s9s paints immediately. If a terminal
  does not answer the standard background-colour query, there is a ~5 second
  pause before the first frame — that is the library, not the app.
- **Not in v1:** CPU/memory metrics, mouse support, config files, remote
  hosts, non-systemd systems.

## Troubleshooting

| What you see | What it means |
| --- | --- |
| `systemctl not found — is systemd running on this machine?` | `systemctl` is not on `PATH`, or this is not a systemd machine |
| `journalctl not found — is systemd running on this machine?` | `journalctl` is not on `PATH` |
| `systemctl did not answer within 5s` | the unit list call hung; the machine is overloaded or D-Bus is stuck |
| `no services match <text>` | the filter found nothing; `esc` clears it |
| `No files found for <unit>.` | the unit has no file on disk (a `not-found` unit) |
| `log stream ended — press r to restart it` | `journalctl -f` stopped; `r` starts a new stream |
| a hint about `systemd-journal`/`adm` | your user cannot read the journal |

## Development

```sh
gofmt -l .                 # must print nothing
go vet ./...
go test ./...
go build -o s9s . && ./tools/ptycheck.py   # drives the real UI in a pty
```

`tools/ptycheck.py` answers the terminal queries a real terminal would,
keeps a virtual screen, and checks the list, the unit view, the log view
(including a fake `journalctl` for byte-array messages and dying streams),
colours, error states and process cleanup. See `../contributing.md` for the
working rules and `../docs/status.md` for what is done.