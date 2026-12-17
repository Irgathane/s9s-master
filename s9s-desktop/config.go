package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/eneso/s9s-core/pkg/auth"
)

// HostConfig is one [[hosts]] entry of the controller config.
type HostConfig struct {
	Name      string `toml:"name"`
	Address   string `toml:"address"`
	AgentPort uint32 `toml:"agent_port"`
	SHUser    string `toml:"ssh_user"`
	SHKey     string `toml:"ssh_key"`
	CAFile    string `toml:"ca_file"` // reserved for later TLS, unused now
}

// Config is ~/.config/s9s/hosts.toml (controller side).
type Config struct {
	ControllerPrivateKey string       `toml:"controller_private_key"`
	DefaultAgentPort     uint32       `toml:"default_agent_port"`
	Hosts                []HostConfig `toml:"hosts"`

	token *auth.Token
}

func DefaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "hosts.toml"
	}
	return filepath.Join(home, ".config", "s9s", "hosts.toml")
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.ControllerPrivateKey == "" {
		return nil, fmt.Errorf("config %s: controller_private_key is required", path)
	}
	token, err := tokenFromKey(cfg.ControllerPrivateKey)
	if err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	cfg.token = token
	if cfg.DefaultAgentPort == 0 {
		cfg.DefaultAgentPort = 5999
	}
	if len(cfg.Hosts) == 0 {
		return nil, fmt.Errorf("config %s: no [[hosts]] entries", path)
	}
	for i, h := range cfg.Hosts {
		if h.Name == "" || h.Address == "" {
			return nil, fmt.Errorf("config %s: hosts[%d] needs name and address", path, i)
		}
	}
	return &cfg, nil
}

func tokenFromKey(priv string) (*auth.Token, error) {
	if _, err := auth.StringToPrivateKey(priv); err != nil {
		return nil, fmt.Errorf("controller_private_key: %w", err)
	}
	return &auth.Token{PrivateKey: priv, Name: "controller"}, nil
}

// Target is the gRPC address for a host, applying the default port.
func (c *Config) Target(h HostConfig) string {
	// An address may already carry a port (gen-hosts-toml writes ip:5999);
	// appending again would produce ip:5999:5999 and every host reads "down".
	if strings.Contains(h.Address, ":") {
		return h.Address
	}
	port := h.AgentPort
	if port == 0 {
		port = c.DefaultAgentPort
	}
	return fmt.Sprintf("%s:%d", h.Address, port)
}
