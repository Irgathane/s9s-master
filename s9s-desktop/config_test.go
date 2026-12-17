package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eneso/s9s-core/pkg/auth"
)

func writeHostsConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hosts.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func testPrivateKey(t *testing.T) string {
	t.Helper()
	kp, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	return auth.PrivateKeyToString(kp.PrivateKey)
}

func TestLoadHostsConfig(t *testing.T) {
	priv := testPrivateKey(t)
	path := writeHostsConfig(t, `
controller_private_key = "`+priv+`"
default_agent_port = 6001

[[hosts]]
name = "vm-web"
address = "192.168.100.10"

[[hosts]]
name = "vm-db"
address = "192.168.100.11"
agent_port = 7001
ca_file = "/etc/s9s/ca.pem"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Hosts) != 2 {
		t.Fatalf("hosts = %d, want 2", len(cfg.Hosts))
	}
	if got := cfg.Target(cfg.Hosts[0]); got != "192.168.100.10:6001" {
		t.Errorf("default port target = %q", got)
	}
	if got := cfg.Target(cfg.Hosts[1]); got != "192.168.100.11:7001" {
		t.Errorf("explicit port target = %q", got)
	}
	if cfg.Hosts[1].CAFile != "/etc/s9s/ca.pem" {
		t.Error("reserved ca_file not parsed")
	}
	if cfg.token == nil {
		t.Error("token not built")
	}
}

func TestLoadHostsConfigDefaults(t *testing.T) {
	priv := testPrivateKey(t)
	path := writeHostsConfig(t, `
controller_private_key = "`+priv+`"

[[hosts]]
name = "a"
address = "10.0.0.1"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultAgentPort != 5999 {
		t.Errorf("default port = %d, want 5999", cfg.DefaultAgentPort)
	}
}

// gen-hosts-toml writes addresses with the port embedded; appending the
// default port again produced ip:5999:5999 and every host read "down".
func TestTargetRespectsEmbeddedPort(t *testing.T) {
	cfg := &Config{DefaultAgentPort: 5999}
	cases := []struct {
		host HostConfig
		want string
	}{
		{HostConfig{Address: "172.197.29.10:5999"}, "172.197.29.10:5999"},
		{HostConfig{Address: "172.197.29.10:6001", AgentPort: 5999}, "172.197.29.10:6001"},
		{HostConfig{Address: "172.197.29.10"}, "172.197.29.10:5999"},
		{HostConfig{Address: "172.197.29.10", AgentPort: 7001}, "172.197.29.10:7001"},
	}
	for _, c := range cases {
		if got := cfg.Target(c.host); got != c.want {
			t.Errorf("Target(%+v) = %q, want %q", c.host, got, c.want)
		}
	}
}

func TestLoadHostsConfigRejectsBad(t *testing.T) {
	priv := testPrivateKey(t)
	cases := map[string]string{
		"no private key": `
[[hosts]]
name = "a"
address = "10.0.0.1"
`,
		"bad private key": `
controller_private_key = "not-base64!"

[[hosts]]
name = "a"
address = "10.0.0.1"
`,
		"no hosts": `
controller_private_key = "` + priv + `"
`,
		"host without address": `
controller_private_key = "` + priv + `"

[[hosts]]
name = "a"
`,
		"broken toml": `[hosts
`,
	}
	for name, body := range cases {
		if _, err := LoadConfig(writeHostsConfig(t, body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := LoadConfig(filepath.Join(t.TempDir(), "missing.toml")); err == nil {
		t.Error("missing file accepted")
	}
}
