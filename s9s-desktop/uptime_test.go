package main

import "testing"

func TestFormatUptime(t *testing.T) {
	cases := []struct {
		secs int64
		want string
	}{
		{42, "42s"},
		{90, "1m 30s"},
		{3600, "1h 0m"},
		{3600 + 24*60, "1h 24m"},
		{86400, "1d 0h"},
		{86400*5 + 3*3600, "5d 3h"},
		{0, "—"},
		{-10, "—"},
	}
	for _, c := range cases {
		if got := formatUptime(c.secs); got != c.want {
			t.Errorf("formatUptime(%d) = %q, want %q", c.secs, got, c.want)
		}
	}
}
