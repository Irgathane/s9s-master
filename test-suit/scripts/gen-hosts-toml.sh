#!/usr/bin/env bash
# Generate desktop hosts.toml from test VMs

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="${SCRIPT_DIR}/.."

# Use the controller private key from the main project
CONTROLLER_KEY_FILE="${ROOT_DIR}/../../.s9s-test-controller.key"
if [[ ! -f "${CONTROLLER_KEY_FILE}" ]]; then
    echo "Generating test controller key..."
    cd "${ROOT_DIR}/../../s9s-core/cmd/s9s-keygen" && go build -o /tmp/s9s-keygen .
    /tmp/s9s-keygen generate --name test-controller --format env | grep S9S_PRIVATE_KEY | cut -d= -f2- > "${CONTROLLER_KEY_FILE}"
fi

CONTROLLER_KEY=$(cat "${CONTROLLER_KEY_FILE}")

cat <<EOF
controller_private_key = "${CONTROLLER_KEY}"

EOF

# Generate hosts entries from VMs
for vm_dir in "${ROOT_DIR}/testing-vms"/*/; do
    if [[ -d "${vm_dir}" ]]; then
        vm_name=$(basename "${vm_dir}")
        [[ -f "${vm_dir}/${vm_name}.qcow2" ]] || continue
        # Get IP from network config
        # -z: addresses: and the - IP line are separate lines
        ip=$(grep -zoP 'addresses:\s*-\s*\K[\d.]+' "${vm_dir}/cloud-init/network-config" 2>/dev/null | tr -d '\0' || echo "")
        if [[ -n "${ip}" ]]; then
            cat <<EOF
[[hosts]]
name = "${vm_name}"
address = "${ip}:5999"

EOF
        fi
    fi
done