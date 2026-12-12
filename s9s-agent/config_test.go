package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eneso/s9s-core/pkg/auth"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func testKey(t *testing.T) string {
	t.Helper()
	kp, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	return auth.PublicKeyToString(kp.PublicKey)
}

func TestLoadConfig(t *testing.T) {
	pub := testKey(t)
	path := writeConfig(t, `
[agent]
listen_addr = "127.0.0.1:6001"

[[agent.authorized_keys]]
name = "controller"
public_key = "`+pub+`"
created_at = 1700000000
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.ListenAddr != "127.0.0.1:6001" {
		t.Errorf("listen addr = %q", cfg.Agent.ListenAddr)
	}
	keys := cfg.Keys()
	if len(keys.Keys) != 1 || keys.Keys[0].PublicKey != pub {
		t.Errorf("keys not loaded: %+v", keys)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	pub := testKey(t)
	path := writeConfig(t, `
[[agent.authorized_keys]]
name = "c"
public_key = "`+pub+`"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.ListenAddr != defaultListenAddr {
		t.Errorf("default listen addr = %q, want %q", cfg.Agent.ListenAddr, defaultListenAddr)
	}
}

func TestLoadConfigRejectsBadConfigs(t *testing.T) {
	cases := map[string]string{
		"no keys": `
[agent]
listen_addr = "127.0.0.1:5999"
`,
		"invalid key": `
[[agent.authorized_keys]]
name = "c"
public_key = "not-base64!"
`,
		"wrong-length key": `
[[agent.authorized_keys]]
name = "c"
public_key = "aGVsbG8="
`,
		"broken toml": `[agent
`,
	}
	for name, body := range cases {
		if _, err := LoadConfig(writeConfig(t, body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := LoadConfig(filepath.Join(t.TempDir(), "missing.toml")); err == nil {
		t.Error("missing file accepted")
	}
}

func TestLoadConfigReservedTLS(t *testing.T) {
	pub := testKey(t)
	path := writeConfig(t, `
[agent]
listen_addr = "127.0.0.1:5999"

[agent.tls]
cert_file = "/tmp/c.crt"
key_file = "/tmp/c.key"

[[agent.authorized_keys]]
name = "c"
public_key = "`+pub+`"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.TLS.CertFile != "/tmp/c.crt" || cfg.Agent.TLS.KeyFile != "/tmp/c.key" {
		t.Errorf("reserved TLS fields not parsed: %+v", cfg.Agent.TLS)
	}
}
