# s9s Project

A k9s-style terminal UI for systemd services — browse units, read unit files, follow live logs. Extended with multi-host support, Docker container management, and a desktop GUI.

## Repositories

| Directory | Description | Language |
|-----------|-------------|----------|
| `s9s/` | Original TUI (v1 complete, read-only local systemd) | Go + bubbletea |
| `s9s-core/` | Shared library: protobuf, gRPC, auth, local clients | Go |
| `s9s-agent/` | gRPC agent runs on VMs (M9: read-only systemd + host health) | Go |
| `s9s-desktop/` | *(planned)* Desktop GUI (Wails v3) | Go + Web |
| `ansible-s9s-agent/` | *(planned)* Ansible role to deploy agent | YAML |

## Documentation

See [`docs/`](docs/) for:
- [Specification](docs/prompt.md) — v1 spec (complete) + v2 draft (agent + GUI, awaiting approval)
- [Status](docs/status.md) — Milestone progress tracker
- [Contributing](contributing.md) — Working rules

## Architecture (Planned v2+)

```
┌─────────────────┐     gRPC (Ed25519)     ┌──────────────┐
│  s9s-tui /      │ ◄────────────────────► │  s9s-agent   │
│  s9s-desktop    │   (port 5999)          │  (per VM)    │
└─────────────────┘                        └──────────────┘
        │                                         │
        │ SSH (fallback)                          │ systemd + docker.sock
        ▼                                         ▼
   ┌─────────┐                              ┌──────────────┐
   │ Controller │                             │  VM (x4)     │
   └─────────┘                              └──────────────┘
```

- **Static IPs** on dedicated bridge (no DHCP, no mDNS)
- **Ed25519 auth** — no rotation, revoke by removing public key
- **Agent deployed via standalone Ansible role**

## Quick Start (v1 TUI)

```bash
cd s9s
go build -o s9s .
./s9s
```

## Code Style

- **Indentation**: 2 spaces (no tabs)
- **Formatter**: `gofmt` (enforced via CI)
- **Linter**: `golangci-lint` (see `.golangci.yml`)

## Sub-project Commands

Each sub-project has its own `Makefile`:

```bash
# s9s-core
cd s9s-core && make proto build test

# s9s (TUI)
cd s9s && go build -o s9s . && ./s9s
```

## License

MIT