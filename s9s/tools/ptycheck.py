#!/usr/bin/env python3
"""Drive s9s in a pseudo-terminal and check what actually reaches the screen.

A real terminal answers bubbletea's startup queries (background colour, cursor
position) and translates nothing; without answers the app waits for a timeout
before its first paint. This script emulates the replies, keeps a virtual
screen from the escape stream, and exits non-zero if a check fails.

Usage: go build -o s9s . && tools/ptycheck.py
"""
import fcntl
import json
import os
import pty
import re
import select
import struct
import subprocess
import sys
import tempfile
import termios
import time
import tty

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
APP = os.path.join(ROOT, "s9s")

REPLIES = [
    (b"\x1b]11;?", b"\x1b]11;rgb:1212/1212/1212\x1b\\"),  # dark background
    (b"\x1b]10;?", b"\x1b]10;rgb:e5e5/e5e5/e5e5\x1b\\"),  # light foreground
    (b"\x1b[6n", b"\x1b[1;1R"),                          # cursor position
]

failures = []


def check(name, condition, detail=""):
    print(f"  {'ok  ' if condition else 'FAIL'} {name}{'' if condition else '  ' + detail}")
    if not condition:
        failures.append(name)


# --- running the app ---------------------------------------------------------

def spawn(cols, rows, env=None):
    pid, fd = pty.fork()
    if pid == 0:
        # a normal colour terminal, not this test shell
        os.environ["TERM"] = "xterm-256color"
        os.environ["COLORTERM"] = "truecolor"
        os.environ.pop("NO_COLOR", None)
        os.environ.pop("FORCE_COLOR", None)
        for key, value in (env or {}).items():
            os.environ[key] = value
        tty.setraw(0)
        os.execv(APP, [os.path.basename(APP)])
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
    return pid, fd


def pump(fd, seconds, out=None, screen=None):
    end = time.time() + seconds
    while time.time() < end:
        r, _, _ = select.select([fd], [], [], 0.03)
        if not r:
            continue
        try:
            chunk = os.read(fd, 65536)
        except OSError:
            return
        if out is not None:
            out += chunk
        if screen is not None:
            screen.feed(chunk)
        for pat, reply in REPLIES:
            n = chunk.count(pat)
            if n:
                os.write(fd, reply * n)


def collect(pid, fd, timeout=3.0):
    end = time.time() + timeout
    while time.time() < end:
        wpid, status = os.waitpid(pid, os.WNOHANG)
        if wpid:
            os.close(fd)
            return os.waitstatus_to_exitcode(status)
        time.sleep(0.05)
    os.kill(pid, 9)
    os.waitpid(pid, 0)
    os.close(fd)
    return "still running"


# --- a fake journalctl, for the cases real logs cannot produce --------------

FAKE_JOURNAL = r"""#!/bin/sh
echo $$ > "$FAKE_PIDFILE"
n=0
while :; do
  n=$((n+1))
  case $((n % 4)) in
    0) pri=3 ;;
    1) pri=4 ;;
    2) pri=7 ;;
    *)  pri=6 ;;
  esac
  if [ $((n % 5)) -eq 0 ]; then
    printf '{"MESSAGE":[104,105],"PRIORITY":"%s","__REALTIME_TIMESTAMP":"1700000000000000"}\n' "$pri"
  else
    printf '{"MESSAGE":"line %s","PRIORITY":"%s","__REALTIME_TIMESTAMP":"1700000000000000"}\n' "$n" "$pri"
  fi
  if [ "$FAKE_FOLLOW" = "1" ]; then
    sleep 0.03
  else
    [ "$n" -ge "$FAKE_LINES" ] && break
    if [ "$FAKE_SLEEP" != "0" ]; then sleep "$FAKE_SLEEP"; fi
  fi
done
"""


def fake_journal(timeout=3.0):
    """A directory with a fake journalctl; returns (bindir, pidfile)."""
    bindir = tempfile.mkdtemp(prefix="s9s-fake-")
    path = os.path.join(bindir, "journalctl")
    with open(path, "w") as fh:
        fh.write(FAKE_JOURNAL)
    os.chmod(path, 0o755)
    return bindir, os.path.join(bindir, "journal.pid")


def alive(pid):
    """True while the child is running; never reaps or closes anything."""
    wpid, _ = os.waitpid(pid, os.WNOHANG)
    return wpid == 0


def wait_gone(pid, timeout=2.0):
    """True once the process is really gone."""
    end = time.time() + timeout
    while time.time() < end:
        try:
            os.kill(pid, 0)
        except ProcessLookupError:
            return True
        time.sleep(0.05)
    return False


# --- just enough terminal to know what is on screen --------------------------

class Screen:
    """Replays the escape stream into a grid, so checks read text, not bytes.

    Rows grow instead of wrapping, so a line that is too wide shows up as an
    overlong row rather than silently shifting everything below it.
    """

    def __init__(self, cols, rows):
        self.cols, self.rows = cols, rows
        self.grid = ["" for _ in range(rows)]
        self.r = self.c = 0
        self.pending = b""

    def resize(self, cols, rows):
        grid = ["" for _ in range(rows)]
        for i in range(min(rows, self.rows)):
            grid[i] = self.grid[i][:cols]
        self.cols, self.rows, self.grid = cols, rows, grid
        self.r = self.c = 0

    def lines(self):
        return [line.rstrip() for line in self.grid]

    def feed(self, data):
        data = self.pending + data
        self.pending = b""
        i = 0
        while i < len(data):
            b = data[i]
            if b == 0x1B:
                if data[i + 1:i + 2] == b"[":
                    j = i + 2
                    while j < len(data) and not (0x40 <= data[j] <= 0x7E):
                        j += 1
                    if j >= len(data):
                        self.pending = data[i:]
                        return
                    self.csi(chr(data[j]), data[i + 2:j].decode("ascii", "ignore"))
                    i = j + 1
                    continue
                if data[i + 1:i + 2] == b"]":
                    bel, st = data.find(b"\x07", i), data.find(b"\x1b\\", i)
                    ends = [e for e in (bel, st + 1 if st >= 0 else -1) if e >= 0]
                    if not ends:
                        self.pending = data[i:]
                        return
                    i = min(ends) + 1
                    continue
                i += 2
                continue
            if b == 0x0D:
                self.c = 0
                i += 1
                continue
            if b == 0x0A:
                self.r = min(self.r + 1, self.rows - 1)
                self.c = 0
                i += 1
                continue
            if b < 0x20:
                i += 1
                continue
            size = 1 if b < 0x80 else (2 if b < 0xE0 else 3 if b < 0xF0 else 4)
            if i + size > len(data):
                self.pending = data[i:]
                return
            self.put(data[i:i + size].decode("utf-8", "replace"))
            i += size

    def put(self, ch):
        if 0 <= self.r < self.rows:
            line = self.grid[self.r]
            if self.c > len(line):
                line += " " * (self.c - len(line))
            self.grid[self.r] = line[:self.c] + ch + line[self.c + 1:]
        self.c += 1

    def csi(self, final, params):
        nums = [int(p) for p in params.lstrip("?").split(";") if p.isdigit()]
        n = nums[0] if nums else 1
        if final in "Hf":
            self.r = (nums[0] - 1) if nums else 0
            self.c = (nums[1] - 1) if len(nums) > 1 else 0
        elif final == "J":
            if params == "2":
                self.grid = ["" for _ in range(self.rows)]
            else:
                self.clear_to_end()
        elif final == "K":
            if params == "2":
                self.grid[self.r] = ""
            else:
                self.clear_to_end()
        elif final == "A":
            self.r = max(self.r - n, 0)
        elif final == "B":
            self.r = min(self.r + n, self.rows - 1)
        elif final == "C":
            self.c = min(self.c + n, self.cols - 1)
        elif final == "D":
            self.c = max(self.c - n, 0)
        elif final == "G":
            self.c = max(n - 1, 0)

    def clear_to_end(self):
        if 0 <= self.r < self.rows:
            self.grid[self.r] = self.grid[self.r][:self.c]


# --- reference data from the real systemd ------------------------------------

def units():
    out = subprocess.check_output(
        ["systemctl", "list-units", "--type=service", "--all", "--output=json"])
    return json.loads(out)


def selected_name(lines):
    for line in lines:
        if line.startswith("▌"):
            return line[2:].split("  ")[0].strip()
    return None


# --- checks ------------------------------------------------------------------

def size_check(cols, rows):
    pid, fd = spawn(cols, rows)
    out = bytearray()
    scr = Screen(cols, rows)
    pump(fd, 1.5, out, scr)
    lines = scr.lines()

    print(f"{cols}x{rows}")
    check("header on the first row", lines[0].startswith(" s9s"), repr(lines[0][:40]))
    footer = lines[rows - 1]
    check("footer on the last row", "quit" in footer, repr(footer[:50]))
    check("no debug readout in the footer", f"{cols}x{rows}" not in footer, repr(footer[:50]))
    check("no line overflows", all(len(line) <= cols for line in lines),
          f"widest {max(map(len, lines))}")
    check("shows services", any(line.startswith("▌") for line in lines))


def list_checks():
    ref = units()
    running = sum(1 for u in ref if u["sub"] == "running")
    failed = sum(1 for u in ref if u["active"] == "failed")

    pid, fd = spawn(110, 24)
    out = bytearray()
    scr = Screen(110, 24)
    pump(fd, 1.5, out, scr)

    header = scr.lines()[0]
    want = f" {len(ref)} services · {running} running · {failed} failed"
    check("header counts match systemctl", want in header, f"{header!r} want {want!r}")
    check("first unit selected", selected_name(scr.lines()) == ref[0]["unit"],
          selected_name(scr.lines()))

    os.write(fd, b"j")
    pump(fd, 0.4, out, scr)
    check("j moves down one", selected_name(scr.lines()) == ref[1]["unit"],
          selected_name(scr.lines()))

    os.write(fd, b"j")
    pump(fd, 0.4, out, scr)
    check("j moves down again", selected_name(scr.lines()) == ref[2]["unit"],
          selected_name(scr.lines()))

    before = selected_name(scr.lines())
    pump(fd, 2.6, out, scr)  # let a refresh happen
    check("refresh keeps the cursor", selected_name(scr.lines()) == before,
          f"{before} -> {selected_name(scr.lines())}")

    os.write(fd, b"k")
    pump(fd, 0.4, out, scr)
    check("k moves up one", selected_name(scr.lines()) == ref[1]["unit"],
          selected_name(scr.lines()))

    os.write(fd, b"G")
    pump(fd, 0.4, out, scr)
    lines = scr.lines()
    check("G jumps to the last unit", selected_name(lines) == ref[-1]["unit"],
          selected_name(lines))
    check("last unit sits on the last table row", ref[-1]["unit"][:20] in lines[22],
          repr(lines[22][:50]))

    os.write(fd, b"g")
    pump(fd, 0.4, out, scr)
    check("g jumps back to the top", selected_name(scr.lines()) == ref[0]["unit"],
          selected_name(scr.lines()))

    os.write(fd, b"\x1b[6~")  # pgdown
    pump(fd, 0.4, out, scr)
    rows = 24 - 3
    want_unit = ref[min(rows, len(ref) - 1)]["unit"]
    check("pgdown moves one page", selected_name(scr.lines()) == want_unit,
          f"{selected_name(scr.lines())} want {want_unit}")

    os.write(fd, b"\x1b[5~")  # pgup
    pump(fd, 0.4, out, scr)
    check("pgup moves back one page", selected_name(scr.lines()) == ref[0]["unit"],
          selected_name(scr.lines()))

    before = selected_name(scr.lines())
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 15, 70, 0, 0))
    scr.resize(70, 15)
    pump(fd, 0.8, out, scr)
    lines = scr.lines()
    check("resize keeps the cursor", selected_name(lines) == before,
          f"{before} -> {selected_name(lines)}")
    shown = [line for line in lines[2:14] if line.strip()]
    check("resize fills the new height with rows",
          lines[0].startswith(" s9s") and "quit" in lines[14] and len(shown) == 12,
          f"{len(shown)} rows at 70x15")
    check("no overflow after resize", all(len(l) <= 70 for l in lines),
          f"widest {max(map(len, lines))}")

    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q exits 0", collect(pid, fd) == 0)


def pick_needle(ref):
    """A filter string that matches a handful of real units."""
    for u in ref:
        cand = u["unit"].split(".")[0][:4].lower()
        n = sum(1 for x in ref
                if cand in x["unit"].lower() or cand in x["description"].lower())
        if 2 <= n <= 20:
            return cand, n
    return "a", sum(1 for x in ref if "a" in x["unit"].lower() or "a" in x["description"].lower())


def filter_checks():
    ref = units()
    needle, expected = pick_needle(ref)
    print(f"  (filtering on {needle!r}: {expected} expected matches)")

    pid, fd = spawn(120, 24)
    out = bytearray()
    scr = Screen(120, 24)
    pump(fd, 1.5, out, scr)

    os.write(fd, b"/")
    pump(fd, 0.4, out, scr)
    check("filter footer shows its keys", "enter apply" in scr.lines()[23],
          repr(scr.lines()[23]))

    os.write(fd, needle.encode())
    pump(fd, 0.6, out, scr)
    lines = scr.lines()
    rows = [l for l in lines[2:23] if l.strip()]
    check("typing filters the list", len(rows) == min(expected, 21),
          f"{len(rows)} rows, {expected} matches")
    check("only matches are shown", all(needle in l.lower() for l in rows),
          repr(rows[:1]))
    first_match = selected_name(lines)
    check("first match is selected", rows and rows[0].startswith("▌"), repr(rows[:1]))

    pump(fd, 2.6, out, scr)  # a refresh must not close the input
    check("refresh does not disturb the input",
          needle in scr.lines()[23] and "enter apply" in scr.lines()[23],
          repr(scr.lines()[23]))
    check("refresh keeps the filtered rows",
          len([l for l in scr.lines()[2:23] if l.strip()]) == min(expected, 21))

    # The letter keys that navigate must type instead of acting.
    for key in (b"j", b"k", b"g", b"G", b"f", b"q"):
        os.write(fd, key)
        pump(fd, 0.2, out, scr)
    check("navigation letters type into the filter",
          needle + "jkgGfq" in scr.lines()[23], repr(scr.lines()[23]))

    for _ in range(6):
        os.write(fd, b"\x7f")
        pump(fd, 0.15, out, scr)
    lines = scr.lines()
    check("backspace edits the filter", needle in lines[23], repr(lines[23]))
    check("those letters did not move the selection",
          selected_name(lines) == first_match, f"{first_match} -> {selected_name(lines)}")

    os.write(fd, b"\x1b")
    pump(fd, 0.5, out, scr)
    lines = scr.lines()
    check("esc clears and closes the filter",
          "enter apply" not in lines[23] and selected_name(lines) == first_match,
          repr(lines[23]))
    check("full list is back", len([l for l in lines[2:23] if l.strip()]) > expected,
          f"{len([l for l in lines[2:23] if l.strip()])} rows")

    os.write(fd, b"/")           # a real terminal sends one key at a time
    pump(fd, 0.2, out, scr)
    os.write(fd, b"zzzznosuchunit")
    pump(fd, 0.6, out, scr)
    check("no matches is explained",
          any("no services match" in l for l in scr.lines()), repr(scr.lines()[2][:40]))
    os.write(fd, b"\x1b")
    pump(fd, 0.5, out, scr)

    os.write(fd, b"/")
    pump(fd, 0.2, out, scr)
    os.write(fd, needle.encode())
    pump(fd, 0.5, out, scr)
    os.write(fd, b"\r")
    pump(fd, 0.5, out, scr)
    lines = scr.lines()
    check("enter keeps the filter applied", "/" + needle in lines[23], repr(lines[23]))
    check("filtered list stays", len([l for l in lines[2:23] if l.strip()]) == min(expected, 21))

    before = selected_name(lines)
    os.write(fd, b"j")
    pump(fd, 0.4, out, scr)
    check("j navigates again once the input is closed",
          selected_name(scr.lines()) != before, f"{before} -> {selected_name(scr.lines())}")

    before = selected_name(scr.lines())
    pump(fd, 2.6, out, scr)  # refresh with a filter applied
    check("refresh keeps the filter and the cursor",
          selected_name(scr.lines()) == before and "/" + needle in scr.lines()[23],
          f"{before} -> {selected_name(scr.lines())}")

    os.write(fd, b"\x1b")
    pump(fd, 0.5, out, scr)
    lines = scr.lines()
    check("esc clears an applied filter from the list",
          "esc clear" not in lines[23] and
          len([l for l in lines[2:23] if l.strip()]) > expected, repr(lines[23]))

    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q quits from a filtered list", collect(pid, fd) == 0)


def open_unit(pid, fd, out, scr, needle):
    os.write(fd, b"\x1b")  # drop any filter left over from the last open
    pump(fd, 0.3, out, scr)
    os.write(fd, b"/")
    pump(fd, 0.25, out, scr)
    os.write(fd, needle.encode())
    pump(fd, 0.4, out, scr)
    os.write(fd, b"\r")   # apply the filter
    pump(fd, 0.3, out, scr)
    os.write(fd, b"\r")   # open the unit
    pump(fd, 1.0, out, scr)
    return scr.lines()


def unit_checks():
    ref = units()
    unit = ref[0]["unit"]
    cat = subprocess.check_output(["systemctl", "cat", unit]).decode()
    cat_lines = [line.rstrip() for line in cat.rstrip("\n").split("\n")]

    pid, fd = spawn(100, 24)
    out = bytearray()
    scr = Screen(100, 24)
    pump(fd, 1.5, out, scr)

    lines = open_unit(pid, fd, out, scr, unit.split(".")[0])
    check("unit view names the unit", unit in lines[0], repr(lines[0]))

    props = ["Description", "LoadState", "ActiveState", "SubState", "MainPID", "FragmentPath"]
    missing = [p for p in props if not any(line.strip().startswith(p) for line in lines[1:8])]
    check("properties block is shown", not missing, f"missing {missing}")
    check("property values are real",
          any("loaded" in line for line in lines[1:8]), repr(lines[1:4]))

    body = [line for line in lines[8:23] if line.strip()]
    check("unit file content is shown", any(cat_lines[0].strip() in line for line in body),
          repr(body[:2]))
    check("unit footer offers the way back", "back" in lines[23], repr(lines[23]))

    top = body[0]
    os.write(fd, b"j")
    pump(fd, 0.4, out, scr)
    scrolled = [line for line in scr.lines()[8:23] if line.strip()]
    check("j scrolls the file", scrolled and scrolled[0] != top, repr(scrolled[:1]))

    os.write(fd, b"G")
    pump(fd, 0.4, out, scr)
    tail = [line for line in scr.lines()[8:23] if line.strip()]
    check("G reaches the end of the file",
          tail and cat_lines[-1].strip() in tail[-1], f"{tail[-1:]!r} want {cat_lines[-1]!r}")

    os.write(fd, b"g")
    pump(fd, 0.4, out, scr)
    top_again = [line for line in scr.lines()[8:23] if line.strip()]
    check("g returns to the top", top_again and top_again[0] == top, repr(top_again[:1]))

    os.write(fd, b"\x1b")
    pump(fd, 0.5, out, scr)
    check("esc returns to the list", "services ·" in scr.lines()[0], repr(scr.lines()[0]))

    # a unit with no file: properties still work, the file area explains why
    missing_unit = next((u["unit"] for u in ref if u["load"] == "not-found"), None)
    if missing_unit:
        lines = open_unit(pid, fd, out, scr, missing_unit)
        check("a missing unit file is explained",
              any("No files found" in line for line in lines),
              repr([l for l in lines if l.strip()][:4]))
        check("a missing unit still shows properties",
              any("not-found" in line for line in lines[1:8]))
        os.write(fd, b"\x1b")
        pump(fd, 0.5, out, scr)

    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q quits from the unit view", collect(pid, fd) == 0)


def unit_size_checks():
    ref = units()
    unit = ref[0]["unit"].split(".")[0]
    for cols, rows in [(60, 14), (30, 10)]:
        pid, fd = spawn(cols, rows)
        out = bytearray()
        scr = Screen(cols, rows)
        pump(fd, 1.5, out, scr)
        lines = open_unit(pid, fd, out, scr, unit)
        print(f"{cols}x{rows} unit view")
        check("unit header on the first row", lines[0].startswith(" s9s"), repr(lines[0][:40]))
        check("unit footer on the last row", "quit" in lines[rows - 1], repr(lines[rows - 1][:40]))
        check("no line overflows", all(len(line) <= cols for line in lines),
              f"widest {max(map(len, lines))}")
        os.write(fd, b"q")
        pump(fd, 0.3, out, scr)
        check("q exits 0", collect(pid, fd) == 0)


def log_body(lines):
    """Everything between the header and the footer."""
    return "\n".join(line for line in lines[1:-1] if line.strip())


def open_logs(pid, fd, out, scr, unit):
    os.write(fd, b"\x1b")  # drop any filter left over
    pump(fd, 0.3, out, scr)
    os.write(fd, b"/")
    pump(fd, 0.25, out, scr)
    os.write(fd, unit.encode())
    pump(fd, 0.4, out, scr)
    os.write(fd, b"\r")   # apply filter
    pump(fd, 0.3, out, scr)
    os.write(fd, b"l")     # open logs
    pump(fd, 1.2, out, scr)
    return scr.lines()


def log_checks():
    """A fake stream: byte-array messages, every priority, and an ending."""
    bindir, pidfile = fake_journal()
    env = {"PATH": f"{bindir}:/usr/bin:/bin", "FAKE_PIDFILE": pidfile,
           "FAKE_FOLLOW": "0", "FAKE_LINES": "5", "FAKE_SLEEP": "0.15"}

    pid, fd = spawn(100, 16, env)
    out = bytearray()
    scr = Screen(100, 16)
    pump(fd, 1.2, out, scr)
    lines = open_logs(pid, fd, out, scr, "cron.service")
    check("log view names the unit and says logs", "logs ·" in lines[0], repr(lines[0]))
    check("footer says what r does", "restart log" in lines[15], repr(lines[15]))

    body = "\n".join(lines[1:15])
    check("string messages are shown", "line 1" in body and "line 4" in body, repr(body[:80]))
    check("byte-array MESSAGE is decoded", "hi" in body, repr(body[:80]))
    check("lines start with a time", re.search(r"\d\d:\d\d:\d\d line 1", body) is not None,
          repr(body[:80]))

    raw = bytes(out)
    check("priority 0-3 is red", b"\x1b[38;2;255;95;95m" in raw)
    check("priority 4 is yellow", b"\x1b[38;2;255;215;95m" in raw)
    check("priority 7 is dim", b"\x1b[38;2;108;108;108m" in raw)
    check("priority 6 is normal", b"\x1b[38;2;221;221;221m" in raw)
    check("stream end is announced and explains r",
          any("log stream ended" in line and "r to restart" in line for line in lines),
          repr([l for l in lines if "ended" in l]))

    os.write(fd, b"r")
    pump(fd, 0.3, out, scr)
    lines = scr.lines()
    check("r restarts the stream",
          not any("log stream ended" in line for line in lines) and
          any("line 1" in line for line in lines), repr(lines[1][:40]))

    journal = int(open(pidfile).read().strip())  # the restarted process
    alive = True
    try:
        os.kill(journal, 0)
    except ProcessLookupError:
        alive = False
    check("restart really started a new journalctl", alive, f"pid {journal}")

    os.write(fd, b"\x1b")
    pump(fd, 0.6, out, scr)
    check("esc leaves the log view", "services ·" in scr.lines()[0], repr(scr.lines()[0]))
    check("esc killed the restarted journalctl", wait_gone(journal), f"pid {journal}")

    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q exits 0", collect(pid, fd) == 0)


def log_follow_checks():
    """A never-ending stream: follow, pause on scroll, resume, kill on esc."""
    bindir, pidfile = fake_journal()
    env = {"PATH": f"{bindir}:/usr/bin:/bin", "FAKE_PIDFILE": pidfile,
           "FAKE_FOLLOW": "1", "FAKE_LINES": "0"}

    pid, fd = spawn(100, 16, env)
    out = bytearray()
    scr = Screen(100, 16)
    pump(fd, 1.2, out, scr)
    lines = open_logs(pid, fd, out, scr, "cron.service")

    check("follow mode is on by default", "paused" not in lines[0], repr(lines[0]))
    first = log_body(lines)
    pump(fd, 0.9, out, scr)
    later = log_body(scr.lines())
    check("new lines keep arriving", first and first != later, f"{first[:40]!r} -> {later[:40]!r}")

    os.write(fd, b"k")
    pump(fd, 0.5, out, scr)
    lines = scr.lines()
    check("scrolling up pauses follow", "paused" in lines[0], repr(lines[0]))
    held = log_body(lines)
    pump(fd, 1.0, out, scr)
    still = log_body(scr.lines())
    check("a paused view does not move", held and held == still, f"{held[:40]!r} -> {still[:40]!r}")

    os.write(fd, b"f")
    pump(fd, 0.6, out, scr)
    lines = scr.lines()
    check("f resumes follow", "paused" not in lines[0], repr(lines[0]))
    resumed = log_body(lines)
    pump(fd, 0.6, out, scr)
    newest = log_body(scr.lines())
    check("follow shows the newest lines again", resumed and resumed != newest,
          f"{resumed[:40]!r} -> {newest[:40]!r}")

    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 12, 60, 0, 0))
    scr.resize(60, 12)
    pump(fd, 0.8, out, scr)
    lines = scr.lines()
    check("log view survives a resize",
          lines[0].startswith(" s9s") and "quit" in lines[11] and
          all(len(l) <= 60 for l in lines), repr(lines[0][:40]))

    journal = int(open(pidfile).read().strip())
    os.write(fd, b"\x1b")
    pump(fd, 0.6, out, scr)
    check("esc killed the streaming journalctl", wait_gone(journal))

    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q exits 0", collect(pid, fd) == 0)


def log_cap_checks():
    """A 6000-line burst: the scrollback must stay capped at 5000."""
    bindir, pidfile = fake_journal()
    env = {"PATH": f"{bindir}:/usr/bin:/bin", "FAKE_PIDFILE": pidfile,
           "FAKE_FOLLOW": "0", "FAKE_LINES": "6000", "FAKE_SLEEP": "0"}

    pid, fd = spawn(100, 16, env)
    out = bytearray()
    scr = Screen(100, 16)
    pump(fd, 1.0, out, scr)
    open_logs(pid, fd, out, scr, "cron.service")
    pump(fd, 8.0, out, scr)

    os.write(fd, b"g")
    pump(fd, 0.5, out, scr)
    body = log_body(scr.lines())
    numbers = [int(m.group(1)) for m in re.finditer(r"line (\d+)", body)]
    check("the oldest lines were dropped", numbers and min(numbers) > 900,
          f"oldest line number on screen: {min(numbers) if numbers else None}")

    os.write(fd, b"G")
    pump(fd, 0.5, out, scr)
    newest = log_body(scr.lines())
    check("the newest lines survived", "line 5999" in newest or "hi" in newest,
          repr(newest.splitlines()[-1:]))
    check("the app survived the burst", alive(pid))

    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q exits 0", collect(pid, fd) == 0)


def real_log_checks():
    """Against the real journal, if this machine has any entries for the unit."""
    ref = units()
    unit = next((u["unit"] for u in ref if u["unit"] == "cron.service"), ref[0]["unit"])
    try:
        raw = subprocess.check_output(["journalctl", "-u", unit, "-n", "5", "-o", "json", "--no-pager"])
    except subprocess.CalledProcessError:
        return
    if not raw.strip():
        print("  (no real journal entries, skipped)")
        return

    pid, fd = spawn(110, 18)
    out = bytearray()
    scr = Screen(110, 18)
    pump(fd, 1.2, out, scr)
    lines = open_logs(pid, fd, out, scr, unit.split(".")[0])
    body = [line for line in lines[1:17] if line.strip()]
    check("real journal lines are on screen",
          any(re.match(r"\d\d:\d\d:\d\d \S", line) for line in body), repr(body[:1]))

    os.write(fd, b"\x1b")
    pump(fd, 0.8, out, scr)
    # -x matches the process name only: a bare "journalctl" substring also hits
    # this script's own shell command line.
    out_ps = subprocess.run(["pgrep", "-x", "journalctl"], capture_output=True, text=True).stdout
    leftover = out_ps.split()
    check("no journalctl is left behind", not leftover, str(leftover))

    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q exits 0", collect(pid, fd) == 0)


FAKE_SYSTEMCTL = r"""#!/bin/sh
case "$1" in
  list-units)
    printf '%s\n' '[{"unit":"demo.service","load":"loaded","active":"active","sub":"running","description":"Demo"},{"unit":"other.service","load":"loaded","active":"inactive","sub":"dead","description":"Other"}]'
    ;;
  *) exit 1 ;;
esac
"""


FAKE_DENIED_JOURNAL = r"""#!/bin/sh
echo "Failed to add match: Permission denied" >&2
exit 1
"""


def log_denied_check():
    """journalctl that dies with a permission error: banner, reason and hint."""
    bindir = tempfile.mkdtemp(prefix="s9s-denied-")
    path = os.path.join(bindir, "journalctl")
    with open(path, "w") as fh:
        fh.write(FAKE_DENIED_JOURNAL)
    os.chmod(path, 0o755)

    pid, fd = spawn(100, 16, {"PATH": f"{bindir}:/usr/bin:/bin"})
    out = bytearray()
    scr = Screen(100, 16)
    pump(fd, 1.2, out, scr)
    lines = open_logs(pid, fd, out, scr, "cron.service")
    text = "\n".join(lines)
    check("a dying stream is announced", "log stream ended" in text, repr(lines[1][:50]))
    check("the reason is shown", "Permission denied" in text, repr(lines[1:4]))
    check("the group hint is shown", "systemd-journal" in text, repr(lines[1:4]))
    check("the footer still works", "quit" in lines[15], repr(lines[15][:40]))

    os.write(fd, b"\x1b")
    pump(fd, 0.4, out, scr)
    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q exits 0", collect(pid, fd) == 0)


def missing_journalctl_check():
    """systemctl works, journalctl does not: the log view must say so."""
    bindir = tempfile.mkdtemp(prefix="s9s-nosys-")
    path = os.path.join(bindir, "systemctl")
    with open(path, "w") as fh:
        fh.write(FAKE_SYSTEMCTL)
    os.chmod(path, 0o755)

    pid, fd = spawn(90, 16, {"PATH": bindir})
    out = bytearray()
    scr = Screen(90, 16)
    pump(fd, 1.2, out, scr)

    os.write(fd, b"l")
    pump(fd, 1.0, out, scr)
    lines = scr.lines()
    check("missing journalctl is reported", any("journalctl not found" in line for line in lines),
          repr([l for l in lines if l.strip()][:3]))
    check("the view still has header and footer",
          lines[0].startswith(" s9s") and "quit" in lines[15], repr(lines[0][:40]))

    os.write(fd, b"\x1b")
    pump(fd, 0.4, out, scr)
    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q exits 0", collect(pid, fd) == 0)


def colour_checks():
    """ACTIVE must be green when active, red when failed, dim when inactive."""
    pid, fd = spawn(110, 24)
    out = bytearray()
    pump(fd, 1.5, out)
    os.write(fd, b"q")
    pump(fd, 0.3, out)
    collect(pid, fd)

    raw = bytes(out)
    check("running units are green", b"\x1b[38;2;95;215;95m" in raw)
    check("inactive units are dim", b"\x1b[38;2;108;108;108m" in raw)
    check("cursor marker is coloured", b"\x1b[38;2;125;86;243m" in raw)
    check("header bar has a background", b"\x1b[48;2;125;86;243m" in raw)


def key_checks():
    for keys, label in [([b"\x03"], "ctrl+c"), ([b"x"], "unknown key x")]:
        pid, fd = spawn(80, 24)
        out = bytearray()
        pump(fd, 1.2, out)
        for k in keys:
            os.write(fd, k)
            pump(fd, 0.3, out)
        code = collect(pid, fd)
        if label.startswith("unknown"):
            check(f"{label} keeps running", code == "still running", f"exit={code}")
        else:
            check(f"{label} exits 0", code == 0, f"exit={code}")


def error_checks():
    """No systemctl on PATH: a readable banner, not a panic."""
    pid, fd = pty.fork()
    if pid == 0:
        os.environ["TERM"] = "xterm-256color"
        os.environ["PATH"] = "/nonexistent"
        os.environ.pop("NO_COLOR", None)
        tty.setraw(0)
        os.execv(APP, [os.path.basename(APP)])
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 90, 0, 0))

    out = bytearray()
    scr = Screen(90, 24)
    pump(fd, 1.0, out, scr)
    lines = scr.lines()
    text = "\n".join(lines)
    check("missing systemctl is reported", "systemctl not found" in text, repr(lines[1][:60]))
    check("error state still draws header and footer",
          lines[0].startswith(" s9s") and "quit" in lines[23])
    check("no panic", "panic:" not in text)

    os.write(fd, b"q")
    pump(fd, 0.3, out, scr)
    check("q quits from the error state", collect(pid, fd) == 0)


if __name__ == "__main__":
    if not os.path.exists(APP):
        sys.exit(f"missing binary: {APP} — run: go build -o s9s .")

    print("layout")
    for cols, rows in [(110, 30), (70, 15), (40, 12), (24, 8), (160, 45)]:
        size_check(cols, rows)

    print("list")
    list_checks()

    print("filter")
    filter_checks()

    print("unit view")
    unit_checks()
    unit_size_checks()

    print("logs (fake stream)")
    log_checks()
    log_follow_checks()
    print("logs (6000-line burst)")
    log_cap_checks()
    print("logs (permission failure)")
    log_denied_check()
    print("logs (no journalctl)")
    missing_journalctl_check()
    print("logs (real journal)")
    real_log_checks()

    print("colour")
    colour_checks()

    print("error state")
    error_checks()

    print("keys")
    key_checks()

    print()
    if failures:
        print(f"FAILED: {len(failures)} check(s): {', '.join(failures)}")
        sys.exit(1)
    print("all checks passed")