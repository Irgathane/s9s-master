package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// sample is the shape systemctl really returns, trimmed to four units.
const sample = `[
 {"unit":"cron.service","load":"loaded","active":"active","sub":"running","description":"Regular background program processing daemon"},
 {"unit":"cups.service","load":"loaded","active":"failed","sub":"failed","description":"CUPS Scheduler"},
 {"unit":"apt-daily.service","load":"loaded","active":"inactive","sub":"dead","description":"Daily apt download activities"},
 {"unit":"auditd.service","load":"not-found","active":"inactive","sub":"dead","description":"auditd.service"}
]`

func sampleUnits(t *testing.T) []service {
	t.Helper()
	var list []service
	if err := json.Unmarshal([]byte(sample), &list); err != nil {
		t.Fatalf("decode sample: %v", err)
	}
	return list
}

func TestDecodeUnits(t *testing.T) {
	list := sampleUnits(t)
	if len(list) != 4 {
		t.Fatalf("got %d units, want 4", len(list))
	}
	want := service{
		Unit:        "cups.service",
		Load:        "loaded",
		Active:      "failed",
		Sub:         "failed",
		Description: "CUPS Scheduler",
	}
	if got := list[1]; got != want {
		t.Errorf("second unit = %+v, want %+v", got, want)
	}
}

func TestDecodeEmptyList(t *testing.T) {
	var list []service
	if err := json.Unmarshal([]byte(`[]`), &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("got %d units, want 0", len(list))
	}
}

const sampleShow = `Id=cron.service
Names=cron.service
Description=Regular background program processing daemon
LoadState=loaded
ActiveState=active
SubState=running
MainPID=730
ExecStart={ path=/usr/sbin/cron ; argv[]=/usr/sbin/cron -f ; ignore_errors=no }
FragmentPath=/usr/lib/systemd/system/cron.service
`

func TestParseShow(t *testing.T) {
	info := parseShow(sampleShow)
	want := unitInfo{
		Description:  "Regular background program processing daemon",
		LoadState:    "loaded",
		ActiveState:  "active",
		SubState:     "running",
		MainPID:      "730",
		FragmentPath: "/usr/lib/systemd/system/cron.service",
	}
	if info != want {
		t.Errorf("parseShow = %+v, want %+v", info, want)
	}
}

func TestParseShowHandlesMissingProperties(t *testing.T) {
	info := parseShow("LoadState=not-found\nActiveState=inactive\nMainPID=0\n")
	if info.FragmentPath != "" {
		t.Errorf("FragmentPath = %q, want empty for a unit with no file", info.FragmentPath)
	}
	if info.LoadState != "not-found" || info.MainPID != "0" {
		t.Errorf("parseShow = %+v", info)
	}
}

func TestParseShowKeepsValuesContainingEquals(t *testing.T) {
	info := parseShow("Description=WantedBy=a=b\n")
	if info.Description != "WantedBy=a=b" {
		t.Errorf("Description = %q", info.Description)
	}
}

func TestSystemctlErrorsAreReadable(t *testing.T) {
	if got := execError(context.Background(), "systemctl", exec.ErrNotFound, ""); !strings.Contains(got.Error(), "systemctl not found") {
		t.Errorf("not found error = %q", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	<-ctx.Done()
	if got := execError(ctx, "systemctl", errors.New("signal: killed"), ""); !strings.Contains(got.Error(), "did not answer") {
		t.Errorf("timeout error = %q", got)
	}

	if got := execError(context.Background(), "systemctl", errors.New("exit 1"), "Failed to connect to bus: Permission denied\nsecond line\n"); !strings.Contains(got.Error(), "Permission denied") {
		t.Errorf("stderr not used: %q", got)
	}
}
