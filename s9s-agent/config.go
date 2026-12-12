package main

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
	"github.com/eneso/s9s-core/pkg/auth"
)

// Config is the agent TOML file (/etc/s9s-agent/config.toml on a VM).
type Config struct {
	Agent struct {
		ListenAddr     string               `toml:"listen_addr"`
		AuthorizedKeys []auth.AuthorizedKey `toml:"authorized_keys"`
		TLS            TLSFiles             `toml:"tls"`
	} `toml:"agent"`
}

// TLSFiles is reserved for later transport encryption (v2 spec): parsed so
// enabling TLS needs no config migration, unused in the first v2 cut.
type TLSFiles struct {
	CertFile string `toml:"cert_file"`
	KeyFile  string `toml:"key_file"`
}

const defaultListenAddr = "0.0.0.0:5999"

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Agent.ListenAddr == "" {
		cfg.Agent.ListenAddr = defaultListenAddr
	}
	if len(cfg.Agent.AuthorizedKeys) == 0 {
		return nil, fmt.Errorf("config %s: no authorized_keys — the agent would reject every request", path)
	}
	for _, k := range cfg.Agent.AuthorizedKeys {
		if _, err := auth.StringToPublicKey(k.PublicKey); err != nil {
			return nil, fmt.Errorf("config %s: key %q: %w", path, k.Name, err)
		}
	}
	return &cfg, nil
}

func (c *Config) Keys() *auth.AuthorizedKeysFile {
	return &auth.AuthorizedKeysFile{Keys: c.Agent.AuthorizedKeys}
}
