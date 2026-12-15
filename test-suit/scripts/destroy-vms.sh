#!/usr/bin/env bash
# Destroy all test VMs and their disks

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="${SCRIPT_DIR}/.."

for vm_dir in "${ROOT_DIR}/testing-vms"/*/; do
    if [[ -d "${vm_dir}" ]]; then
        vm_name=$(basename "${vm_dir}")
        if virsh domstate "${vm_name}" &>/dev/null; then
            echo "Destroying ${vm_name}..."
            virsh destroy "${vm_name}" 2>/dev/null || true
            virsh undefine "${vm_name}" --remove-all-storage 2>/dev/null || true
        fi
    fi
done

# Also clean up any leftover cloud-init ISOs
find "${ROOT_DIR}/testing-vms" -name "cloud-init.iso" -delete 2>/dev/null || true

echo "All VMs destroyed"