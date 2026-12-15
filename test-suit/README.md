# test-suit — M13.1 VM Test Infrastructure

Local libvirt VMs for testing s9s desktop against real systemd + Docker workloads.

## Prerequisites

```bash
# On Ubuntu/Debian host. Ubuntu 26.04+ has no qemu-kvm package:
# use qemu-system-x86 + qemu-utils instead.
sudo apt update
sudo apt install -y \
    qemu-system-x86 qemu-utils libvirt-daemon-system libvirt-clients bridge-utils \
    cloud-image-utils genisoimage \
    wget curl jq
sudo usermod -aG libvirt,kvm $USER
newgrp libvirt
```

A host JDK is **optional**: `make build-jars` compiles in a Podman container
(`eclipse-temurin:21-jdk-jammy`) when `javac` is absent.

## Quick Start

```bash
cd test-suit

# 1. Download base image + build Java JARs + create libvirt network
make base-img build-jars setup-net

# 2. Create VMs (clones base, injects cloud-init, defines in libvirt)
make vms-create

# 3. Start VMs and wait for SSH
make vms-up

# 4. Generate desktop config and launch
make desktop
```

This will:
- Create `vm1-java` (172.197.29.10) — 3 dummy Java systemd services
- Create `vm2-docker-java` (172.197.29.11) — same + Docker CE + 2 busybox containers
- Launch s9s-desktop with `hosts.toml` pointing to both VMs on port 5999

## VM Profiles

| VM | IP | Profile | Services |
|---|---|---|---|
| `vm1-java` | 172.197.29.10 | `java` | dummy1, dummy2, dummy3 (systemd) |
| `vm2-docker-java` | 172.197.29.11 | `docker-java` | dummy1, dummy2, dummy3 + Docker CE + 2 busybox containers |

## Commands

| Command | Description |
|---|---|
| `make base-img` | Download Ubuntu 24.04 cloud-img |
| `make build-jars` | Build dummy Java JARs |
| `make setup-net` | Create libvirt network `s9s-test` |
| `make vms-create` | Clone base + cloud-init + define VMs |
| `make vms-up` | Start VMs, wait for SSH |
| `make vms-down` | Graceful shutdown |
| `make vms-destroy` | Delete VMs + disks |
| `make vms-status` | Show VM states |
| `make gen-hosts-toml` | Generate `hosts.toml` for desktop |
| `make desktop` | Launch s9s-desktop with generated config |
| `make clean` | Destroy everything, remove artifacts |

## Architecture

```
test-suit/
├── base-img/
│   └── ubuntu-24.04-server-cloudimg-amd64.qcow2
├── testing-vms/
│   ├── vm1-java/           (cloned disk + cloud-init ISO)
│   └── vm2-docker-java/    (cloned disk + cloud-init ISO)
├── cloud-init/
│   ├── user-data.yaml      # packages, services, JARs (base64)
│   ├── network-config.yaml # static IP per VM
│   └── meta-data.yaml      # instance-id, hostname
├── scripts/
│   ├── download-base-img.sh
│   ├── setup-libvirt-network.sh
│   ├── build-java-services.sh
│   ├── create-vm.sh
│   ├── start-vms.sh
│   ├── stop-vms.sh
│   ├── destroy-vms.sh
│   └── gen-hosts-toml.sh
├── java-services/
│   ├── dummy1/Dummy1.java  (logs INFO/WARN every 5s)
│   ├── dummy2/Dummy2.java  (logs INFO/ERROR every 7s)
│   └── dummy3/Dummy3.java  (logs DEBUG/INFO every 3s)
└── Makefile
```

## Libvirt Network

- Name: `s9s-test`
- Bridge: `virbr-s9s`
- Subnet: `172.197.29.0/24` (unusual to avoid conflicts)
- Gateway: `172.197.29.1`
- DHCP range: `172.197.29.10-20` (static IPs assigned via cloud-init)

## Cloud-Init Details

- **user-data**: Installs OpenJDK 21, (Docker CE for docker-java profile), writes 3 JARs as base64, creates 3 systemd services, enables/starts them
- **network-config**: Static IP + gateway + DNS, matched by MAC address
- **meta-data**: Instance ID and hostname

## SSH Access

```bash
# SSH key generated at first run: testing-vms/id_rsa
ssh -i testing-vms/id_rsa ubuntu@172.197.29.10
ssh -i testing-vms/id_rsa ubuntu@172.197.29.11
```

## Dummy Java Services

Each service runs `java -jar /opt/dummy{N}.jar` as a systemd service (`dummy1.service`, `dummy2.service`, `dummy3.service`), logging to stdout/stderr with different patterns and intervals — visible in `journalctl -u dummy1 -f` and in s9s-desktop live logs.

## Next: M14 ansible-s9s-agent

After M13.1 is working, M14 will deploy `s9s-agent` to these VMs via Ansible, then desktop connects to port 5999 for real agent data.