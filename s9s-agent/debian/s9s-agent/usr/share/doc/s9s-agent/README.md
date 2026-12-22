# s9s-agent

gRPC agent for the s9s project. Runs on a host (VM or this PC), exposes its
systemd units over the network, authenticated with Ed25519-signed requests.
Part of v2 — see `../docs/prompt.md` Part 2.

**Status (Milestone 10):** systemd RPCs (`ListUnits`, `GetUnit`, `StreamLogs`),
container RPCs (`ListContainers`, `GetContainer`, `StreamContainerLogs`,
`GetContainerStats`) and `HostService` health/info. Control actions
(`ControlUnit`, `ControlContainer`) work but **require `confirm=true`**;
without it the agent answers `FailedPrecondition`. Hosts without a container
socket still serve systemd; container RPCs answer `Unavailable` with a hint.

## Build and run (development)

```sh
make build
# config with at least one authorized public key:
./bin/s9s-agent --config config.example.toml --listen 127.0.0.1:5999
```

On a VM the config lives at `/etc/s9s-agent/config.toml` and the agent runs
as a systemd service (Ansible role, Milestone 14). SIGTERM/SIGINT close all
live log streams and stop the server cleanly.

## Auth

Every RPC must carry gRPC metadata: the controller's public key, a µs
timestamp, and an Ed25519 signature over `method + SHA-256(payload) +
timestamp` (see `s9s-core/pkg/auth`). The agent rejects unknown keys, bad
signatures, and timestamps more than 300s off. The private key never leaves
the controller. Transport is plaintext on the isolated bridge for now; TLS
config fields are reserved.

## Tests

```sh
make test   # includes bufconn end-to-end auth tests (no network, no systemd needed)
```
