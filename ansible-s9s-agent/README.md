# s9s-agent Ansible Role

Deploy and configure the s9s-agent on Linux hosts with systemd.

## Requirements

- Ansible 2.9+
- Target hosts: Linux with systemd (Ubuntu 20.04+, Debian 11+)
- s9s-agent binary built locally (`make build` in `s9s-agent/`)
- s9s-keygen and s9s-client binaries built (`make build` in `s9s-core/`)

## Role Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `s9s_agent_binary_local_path` | `{{ playbook_dir }}/../s9s-agent/s9s-agent` | Path to locally built agent binary |
| `s9s_agent_install_path` | `/usr/local/bin/s9s-agent` | Installation path on target |
| `s9s_agent_listen_addr` | `0.0.0.0:5999` | Agent listen address |
| `s9s_agent_service_user` | `s9s-agent` | Service user (created if needed) |
| `s9s_agent_service_group` | `s9s-agent` | Service group |
| `s9s_agent_log_level` | `info` | Log level (debug, info, warn, error) |
| `s9s_agent_controller_key_dir` | `{{ playbook_dir }}/../keys` | Directory for controller keypair |
| `s9s_agent_generate_controller_key` | `true` | Generate controller keypair if missing |
| `s9s_agent_authorized_keys` | `[]` | List of controller public keys (populated automatically) |
| `s9s_agent_service_name` | `s9s-agent` | Systemd service name |
| `s9s_agent_service_enabled` | `true` | Enable service on boot |
| `s9s_agent_service_state` | `started` | Service state (started, stopped, reloaded) |

## Example Playbook

```yaml
---
- name: Deploy s9s-agent to test VMs
  hosts: test_vms
  become: yes
  roles:
    - ansible-s9s-agent
```

## Example Inventory

```ini
[test_vms]
vm1-java ansible_host=172.197.29.10
vm2-docker-java ansible_host=172.197.29.11

[test_vms:vars]
ansible_user=ubuntu
ansible_ssh_private_key_file=~/.ssh/id_rsa
```

## Usage with test-suit

```bash
# Build the agent and tools
cd s9s-agent && make build
cd ../s9s-core && make build

# Create inventory for test VMs
cat > inventory.ini <<EOF
[test_vms]
vm1-java ansible_host=172.197.29.10
vm2-docker-java ansible_host=172.197.29.11

[test_vms:vars]
ansible_user=ubuntu
ansible_ssh_private_key_file=~/.ssh/id_rsa
EOF

# Create playbook
cat > deploy-agent.yml <<EOF
---
- name: Deploy s9s-agent
  hosts: test_vms
  become: yes
  roles:
    - ansible-s9s-agent
EOF

# Run the playbook
ansible-playbook -i inventory.ini deploy-agent.yml
```

## What the Role Does

1. **Generates controller keypair** (if it doesn't exist) using `s9s-keygen`
2. **Creates service user/group** (`s9s-agent`)
3. **Copies agent binary** to `/usr/local/bin/s9s-agent`
4. **Deploys configuration** to `/etc/s9s/agent.toml` with controller private key
5. **Creates systemd unit** at `/etc/systemd/system/s9s-agent.service`
6. **Enables and starts** the service
7. **Health checks** via gRPC to verify the agent is running

## Security Notes

- Agent runs as dedicated `s9s-agent` user (not root)
- Systemd unit includes security hardening (NoNewPrivileges, ProtectSystem, etc.)
- Controller private key stored in `/etc/s9s/agent.toml` (mode 0640, readable by service group)
- Future: TLS support reserved in config but disabled by default

## Future Enhancements

- GitHub release downloads (instead of local binary)
- Windows support (separate role or task)
- Controller's `hosts.toml` management (separate role)
- TLS configuration
- Resource limits customization
- Log rotation setup

## License

MIT

## Author Information

EnesOzyurt - Irgathane