#!/usr/bin/env bash
# Start all test VMs

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="${SCRIPT_DIR}/.."

# Ensure libvirt network is up
"${SCRIPT_DIR}/setup-libvirt-network.sh"

# Start VMs
for vm_dir in "${ROOT_DIR}/testing-vms"/*/; do
    if [[ -d "${vm_dir}" ]]; then
        vm_name=$(basename "${vm_dir}")
        [[ -f "${vm_dir}/${vm_name}.qcow2" ]] || continue
        if ! virsh domstate "${vm_name}" 2>/dev/null | grep -q running; then
            echo "Starting ${vm_name}..."
            virsh start "${vm_name}"
        else
            echo "${vm_name} already running"
        fi
    fi
done

echo "All VMs started. Waiting for SSH..."
sleep 10

# Wait for SSH
for vm_dir in "${ROOT_DIR}/testing-vms"/*/; do
    if [[ -d "${vm_dir}" ]]; then
        vm_name=$(basename "${vm_dir}")
        [[ -f "${vm_dir}/${vm_name}.qcow2" ]] || continue
        # Get IP from network config
        # -z: addresses: and the - IP line are separate lines
        ip=$(grep -zoP 'addresses:\s*-\s*\K[\d.]+' "${vm_dir}/cloud-init/network-config" 2>/dev/null | tr -d '\0' || echo "")
        if [[ -n "${ip}" ]]; then
            echo -n "Waiting for ${vm_name} (${ip})... "
            for i in {1..30}; do
                if ssh -o ConnectTimeout=2 -o StrictHostKeyChecking=no -i "${ROOT_DIR}/testing-vms/id_rsa" ubuntu@"${ip}" "echo ok" &>/dev/null; then
                    echo "ready"
                    break
                fi
                sleep 2
            done
        fi
    fi
done

echo "All VMs ready"