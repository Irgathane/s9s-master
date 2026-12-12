# s9s-core

Shared Go module for the s9s project — types, gRPC definitions, and client libraries for systemd and Docker management across multiple hosts.

## Structure

```
s9s-core/
├── proto/                    # Protobuf definitions (buf module root)
│   ├── s9s.proto             # gRPC service definitions
│   └── buf.yaml              # Buf module configuration
├── gen/proto/                # Generated Go code (flat, package v1)
├── pkg/                      # Public API — importable by s9s-agent/s9s-desktop
│   ├── auth/                 # Ed25519 authentication
│   ├── grpc/                 # gRPC client implementations
│   ├── systemd/              # Local systemd client (for agent)
│   ├── docker/               # Local Docker/Podman client (for agent)
│   └── types/                # Shared Go types + stream interfaces
├── cmd/
│   └── s9s-keygen/           # Keypair generation tool
├── config.example.toml       # Example configuration
├── buf.gen.yaml              # Buf generation config (local plugins)
├── Makefile                  # Build commands
└── go.mod                    # Go module
```

The shared packages live under `pkg/` (moved from `internal/` in Milestone 8,
2026-12-09) so separate modules like `s9s-agent` and `s9s-desktop` can import
them. Verified with a throwaway external consumer module.

## Quick Start

```bash
# Install dependencies
make install-buf
make install-protoc-gen

# Generate protobuf code
make proto

# Build
make build

# Build keygen tool
make build-keygen
```

## Generating Keys

```bash
# Generate a new controller keypair
./bin/s9s-keygen generate --name "my-controller" --format toml --output controller.toml

# Generate agent authorized_keys config from controller keys
./bin/s9s-keygen auth-config --keys-file controller-keys.json --output authorized_keys.toml

# Extract public key from private key
./bin/s9s-keygen public-key --private-key "BASE64_PRIVATE_KEY"
```

## Configuration

### Controller (`~/.config/s9s/hosts.toml`)

```toml
controller_private_key = "BASE64_ED25519_PRIVATE_KEY"
default_agent_port = 5999
default_ssh_user = "ubuntu"
default_ssh_key = "~/.ssh/id_ed25519"

[[hosts]]
name = "vm-web"
address = "192.168.100.10"
agent_port = 5999
ssh_user = "ubuntu"
ssh_key = "~/.ssh/id_ed25519"
```

### Agent (`/etc/s9s-agent/config.toml` on each VM)

```toml
[agent]
listen_addr = "0.0.0.0:5999"

[[agent.authorized_keys]]
name = "controller"
public_key = "BASE64_ED25519_PUBLIC_KEY"
created_at = 1700000000
```

## Authentication

Uses **Ed25519** keypairs for mutual authentication:

- **Controller** holds private key, sends public key with each request — the
  private key never leaves the controller
- **Agent** stores authorized public keys, verifies controller identity
- No token rotation, no clock dependency — keys valid until revoked
- Revocation = remove public key from agent config + restart agent

Status (M9, 2026-12-09): key generation, per-request signing
(`BuildRequestMetadata`/`VerifyRequestMetadata`: method + SHA-256(payload) +
µs timestamp, ±300s window) and TOML parsing (`ParseAuthorizedKeysFile`) are
implemented and tested. `s9s-agent` enforces them on every RPC.
`s9s-keygen auth-config` emits `[[agent.authorized_keys]]` entries, directly
mergeable into the agent config.

## gRPC Services

Defined in `proto/s9s.proto`:

| Service | Methods |
|---------|---------|
| `SystemdService` | ListUnits, GetUnit, ControlUnit, StreamLogs |
| `DockerService` | ListContainers, GetContainer, StreamContainerLogs, GetContainerStats, ControlContainer |
| `HostService` | HealthCheck, GetHostInfo |
| `AgentService` | Combined service (all of the above) |

## Local Clients (for Agent)

The agent uses local implementations that call `systemctl` and the Docker API directly:

- `pkg/systemd/client.go` — wraps `systemctl`/`journalctl` with JSON output;
  log streaming handles string and byte-array `MESSAGE`, µs-string timestamps
  and string `PRIORITY`, and kills/reaps the subprocess on close
- `pkg/docker/client.go` — Docker Go SDK v28; works against Docker **or
  Podman** (see below)

### Podman

Podman exposes a Docker-compatible API, so the same client works unchanged.
With `DOCKER_HOST` unset it probes, in order:

1. `/var/run/docker.sock`
2. `$XDG_RUNTIME_DIR/podman/podman.sock` (rootless)
3. `/run/podman/podman.sock` (rootful)

Enable the rootless socket once per user:

```bash
systemctl --user enable --now podman.socket
```

Or point at any socket explicitly: `DOCKER_HOST=unix:///run/user/1000/podman/podman.sock`.

Podman differences handled: TTY vs framed log streams, lowercase blkio ops,
missing `online_cpus`/per-CPU stats (falls back to per-CPU list, then host CPU
count). CPU% is 0 when the daemon reports no system CPU usage.

## Usage in Other Repos

```go
import (
    s9sgrpc "github.com/eneso/s9s-core/pkg/grpc"
    "github.com/eneso/s9s-core/pkg/types"
)

// Create client. Defaults to plaintext transport (v2 spec: isolated bridge,
// signed requests); pass grpc.WithTransportCredentials(...) later for TLS.
client, err := s9sgrpc.NewClient("192.168.100.10:5999")
defer client.Close()

// List units
resp, err := client.ListUnits(ctx, &types.ListUnitsRequest{
    Host: hostRef,
    All:  true,
})

// Stream logs
stream, err := client.StreamLogs(ctx, &types.StreamLogsRequest{
    Host:      hostRef,
    UnitName:  "nginx.service",
    TailLines: 200,
    Follow:    true,
})
for {
    entry, err := stream.Recv()
    if err == io.EOF { break }
    // process entry.Entry
}
```

## Dependencies

- `google.golang.org/grpc` — gRPC
- `google.golang.org/protobuf` — Protobuf
- `github.com/docker/docker v28.5.2+incompatible` — Docker/Podman client
- `github.com/BurntSushi/toml v1.6.0` — authorized-keys/config parsing
- `github.com/spf13/cobra` — CLI for keygen
- `golang.org/x/crypto` — Ed25519 support

Code generation uses `buf` with the local `protoc-gen-go` and
`protoc-gen-go-grpc` plugins (`make install-buf install-protoc-gen`).
The grpc-gateway (HTTP/JSON) layer was dropped — nothing used it; re-add it
only if an HTTP API is actually wanted.

## License

MIT