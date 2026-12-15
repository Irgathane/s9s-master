#!/usr/bin/env bash
# Stop all test VMs gracefully

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="${SCRIPT_DIR}/.."

for vm_dir in "${ROOT_DIR}/testing-vms"/*/; do
    if [[ -d "${vm_dir}" ]]; then
        vm_name=$(basename "${vm_dir}")
        if virsh domstate "${vm_name}" 2>/dev/null | grep -q running; then
            echo "Shutting down ${vm_name}..."
            virsh shutdown "${vm_name}"
        fi
    fi
done

echo "Waiting for VMs to stop..."
for i in {1..30}; do
    all_stopped=true
    for vm_dir in "${ROOT_DIR}/testing-vms"/*/; do
        if [[ -d "${vm_dir}" ]]; then
            vm_name=$(basename "${vm_dir}")
            if virsh domstate "${vm_name}" 2>/dev/null | grep -q running; then
                all_stopped=false
            fi
        fi
    done
    if [[ "${all_stopped}" == "true" ]]; then
        echo "All VMs stopped"
        exit 0
    fi
    sleep 2
done

echo "Timeout waiting for VMs to stop"
exit 1