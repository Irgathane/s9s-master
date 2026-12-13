# s9s Project

A k9s-style terminal UI for systemd services — browse units, read unit files, follow live logs. Extended with multi-host support, Docker container management, and a desktop GUI.

## Repositories

| Directory | Description | Language |
|-----------|-------------|----------|
| `s9s/` | Original TUI (v1 complete, read-only local systemd) | Go + bubbletea |
| `s9s-core/` | Shared library: protobuf, gRPC, auth, local clients | Go |
| `s9s-agent/` | gRPC agent runs on VMs (M10: systemd + containers, confirm-gated controls) | Go |
| `s9s-desktop/` | Desktop GUI (Fyne v2, pure Go; M11: hosts + health skeleton) | Go |
| `ansible-s9s-agent/` | *(planned)* Ansible role to deploy agent | YAML |

## Documentation

See [`docs/`](docs/) for:
- [Specification](docs/prompt.md) — v1 spec (complete) + v2 draft (agent + GUI, awaiting approval)
- [Status](docs/status.md) — Milestone progress tracker
- [Contributing](contributing.md) — Working rules

## Architecture (v2)

```mermaid
flowchart LR
    subgraph controller["Controller PC"]
        desktop["s9s-desktop<br/>(GUI, Fyne — pure Go)"]
    end

    subgraph vm["VM ×4 — static IPs on a dedicated bridge"]
        agent["s9s-agent<br/>gRPC :5999"]
        systemd["systemd<br/>(systemctl / journalctl)"]
        socket["Podman / Docker socket"]
        agent --> systemd
        agent --> socket
    end

    desktop -- "gRPC · Ed25519-signed requests" --> agent
    ansible["ansible-s9s-agent<br/>(deploys the agent)"] -.-> agent
```

The v1 TUI (`s9s/`) stays local-only and read-only; remote mode for it is a
possible later addition, not part of the first v2 cut.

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