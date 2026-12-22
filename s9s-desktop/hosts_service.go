package main

import (
	"context"
	"sync"
	"time"

	s9sgrpc "github.com/eneso/s9s-core/pkg/grpc"
	"github.com/eneso/s9s-core/pkg/types"
	"google.golang.org/grpc"
)

// HostStatus is one row of the hosts view, shaped for the frontend.
type HostStatus struct {
	Name            string
	Address         string
	Healthy         bool
	Error           string
	Hostname        string
	OS              string
	Kernel          string
	UptimeSeconds   int64
	AgentVersion    string
	DockerAvailable bool
}

type HostsService struct {
	cfg     *Config
	cfgErr  error
	cfgPath string
	timeout time.Duration
	// dialOpts lets tests reach an in-memory server; nil in production.
	dialOpts []grpc.DialOption

	// cache stores the last known status for each host to avoid redundant RPC calls
	cache   map[string]HostStatus
	cacheMu sync.RWMutex
}

func NewHostsService(path string) *HostsService {
	cfg, err := LoadConfig(path)
	return &HostsService{
		cfg:     cfg,
		cfgErr:  err,
		cfgPath: path,
		timeout: 3 * time.Second,
		cache:   make(map[string]HostStatus),
	}
}

func (s *HostsService) ConfigPath() string { return s.cfgPath }

func (s *HostsService) ConfigError() string {
	if s.cfgErr != nil {
		return s.cfgErr.Error()
	}
	return ""
}

// ListHosts checks every configured host concurrently; one dead host never
// blocks or hides the others.
func (s *HostsService) ListHosts() []HostStatus {
	if s.cfg == nil {
		return nil
	}
	out := make([]HostStatus, len(s.cfg.Hosts))
	var wg sync.WaitGroup
	for i, h := range s.cfg.Hosts {
		wg.Add(1)
		go func(i int, h HostConfig) {
			defer wg.Done()
			out[i] = s.check(h)
		}(i, h)
	}
	wg.Wait()

	// Update cache with latest statuses
	s.cacheMu.Lock()
	if s.cache == nil {
		s.cache = make(map[string]HostStatus)
	}
	for _, status := range out {
		s.cache[status.Name] = status
	}
	s.cacheMu.Unlock()

	return out
}

func (s *HostsService) check(h HostConfig) HostStatus {
	st := HostStatus{Name: h.Name, Address: s.cfg.Target(h)}
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	c, err := s9sgrpc.NewClientWithToken(st.Address, s.cfg.token, s.dialOpts...)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	defer c.Close()

	resp, err := c.HealthCheck(ctx, &types.HealthCheckRequest{})
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.Healthy = resp.Healthy
	st.Hostname = resp.Info.Hostname
	st.OS = resp.Info.OS
	st.Kernel = resp.Info.Kernel
	st.UptimeSeconds = resp.Info.UptimeSeconds
	st.AgentVersion = resp.Info.AgentVersion
	st.DockerAvailable = resp.Info.DockerAvailable
	return st
}

// ClientForHost returns a connected gRPC client for the given host name,
// or an error if the host is not found or connection fails.
// Caller must Close() the client when done.
func (s *HostsService) ClientForHost(name string) (s9sgrpc.AgentClient, error) {
	if s.cfg == nil {
		return nil, nil
	}
	for _, h := range s.cfg.Hosts {
		if h.Name == name {
			addr := s.cfg.Target(h)
			return s9sgrpc.NewClientWithToken(addr, s.cfg.token, s.dialOpts...)
		}
	}
	return nil, nil
}

// HostRef returns the types.HostRef for the given host name.
func (s *HostsService) HostRef(name string) types.HostRef {
	if s.cfg == nil {
		return types.HostRef{}
	}
	for _, h := range s.cfg.Hosts {
		if h.Name == name {
			return types.HostRef{
				Name:       h.Name,
				Address:    h.Address,
				AgentPort:  h.AgentPort,
				SSHUser:    h.SHUser,
				SSHKeyPath: h.SHKey,
				Token:      s.cfg.ControllerPrivateKey,
			}
		}
	}
	return types.HostRef{}
}

// HostStatus returns the cached status for the given host name.
// Returns false if the host is not found in the cache.
func (s *HostsService) HostStatus(name string) (HostStatus, bool) {
	s.cacheMu.RLock()
	defer s.cacheMu.RUnlock()
	status, ok := s.cache[name]
	return status, ok
}
