#!/usr/bin/env bash
# Create a test VM from base image with cloud-init
# Usage: create-vm.sh <vm-name> <static-ip> <profile> [mac-address]
# Profile: java | docker-java

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="${SCRIPT_DIR}/.."

VM_NAME="${1:-}"
STATIC_IP="${2:-}"
PROFILE="${3:-}"
MAC_ADDR="${4:-}"

if [[ -z "${VM_NAME}" || -z "${STATIC_IP}" || -z "${PROFILE}" ]]; then
    echo "Usage: $0 <vm-name> <static-ip> <profile> [mac-address]"
    echo "  profile: java | docker-java"
    exit 1
fi

if [[ "${PROFILE}" != "java" && "${PROFILE}" != "docker-java" ]]; then
    echo "Error: profile must be 'java' or 'docker-java'"
    exit 1
fi

# Derive MAC if not provided (based on last octet of IP)
if [[ -z "${MAC_ADDR}" ]]; then
    LAST_OCTET=$(echo "${STATIC_IP}" | cut -d. -f4)
    MAC_ADDR=$(printf "52:54:00:9a:8b:%02x" "${LAST_OCTET}")
fi

VM_DIR="${ROOT_DIR}/testing-vms/${VM_NAME}"
BASE_IMG="${ROOT_DIR}/base-img/ubuntu-24.04-server-cloudimg-amd64.qcow2"
VM_DISK="${VM_DIR}/${VM_NAME}.qcow2"
CLOUD_INIT_DIR="${VM_DIR}/cloud-init"
CI_ISO="${VM_DIR}/cloud-init.iso"

# Idempotent: re-running vms-create/vms-up must not touch a live VM's disk.
if virsh dominfo "${VM_NAME}" &>/dev/null && [[ -f "${VM_DISK}" ]]; then
    echo "VM ${VM_NAME} already defined — skipping creation"
    exit 0
fi

mkdir -p "${VM_DIR}" "${CLOUD_INIT_DIR}"

# Check base image exists
if [[ ! -f "${BASE_IMG}" ]]; then
    echo "Base image not found: ${BASE_IMG}"
    echo "Run: ${SCRIPT_DIR}/download-base-img.sh"
    exit 1
fi

# Check JARs exist
JAR_DIR="${ROOT_DIR}/testing-vms/jars"
if [[ ! -f "${JAR_DIR}/dummy1.jar" ]]; then
    echo "Java JARs not found. Run: ${SCRIPT_DIR}/build-java-services.sh"
    exit 1
fi

# Generate SSH key if not exists
SSH_KEY="${ROOT_DIR}/testing-vms/id_rsa"
if [[ ! -f "${SSH_KEY}" ]]; then
    echo "Generating SSH key pair..."
    ssh-keygen -t rsa -b 2048 -f "${SSH_KEY}" -N "" -q
fi
SSH_PUBKEY=$(cat "${SSH_KEY}.pub")

# Read and encode JARs
DUMMY1_B64=$(base64 -w0 "${JAR_DIR}/dummy1.jar")
DUMMY2_B64=$(base64 -w0 "${JAR_DIR}/dummy2.jar")
DUMMY3_B64=$(base64 -w0 "${JAR_DIR}/dummy3.jar")

# Profile-specific content. Docker CE is not in Ubuntu repos: the repo is set
# up in runcmd (packages: runs before any apt source exists). The two busybox
# spam containers give the desktop live log streams to follow.
if [[ "${PROFILE}" == "docker-java" ]]; then
    PROFILE_PACKAGES=""
    # No leading indent (template supplies it); & escaped for sed replacement.
    PROFILE_RUNCMD="- install -m 0755 -d /etc/apt/keyrings\n  - curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc\n  - chmod a+r /etc/apt/keyrings/docker.asc\n  - echo 'deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu noble stable' > /etc/apt/sources.list.d/docker.list\n  - apt-get update\n  - apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin\n  - usermod -aG docker ubuntu\n  - docker run -d --name spam1 --restart always busybox sh -c 'i=0; while true; do i=\$((i+1)); echo \"spam1 tick \$i\"; sleep 1; done'\n  - docker run -d --name spam2 --restart always busybox sh -c 'i=0; while true; do i=\$((i+1)); echo \"spam2 warn \$i\" >\&2; sleep 2; done'"
else
    PROFILE_PACKAGES=""
    PROFILE_RUNCMD=""
fi

# Generate user-data
sed -e "s/{VMNAME}/${VM_NAME}/g" \
    -e "s|{SSH_PUBKEY}|${SSH_PUBKEY}|g" \
    -e "s|{PROFILE_PACKAGES}|${PROFILE_PACKAGES}|g" \
    -e "s|{PROFILE_RUNCMD}|${PROFILE_RUNCMD}|g" \
    -e "s|{DUMMY1_JAR_BASE64}|${DUMMY1_B64}|g" \
    -e "s|{DUMMY2_JAR_BASE64}|${DUMMY2_B64}|g" \
    -e "s|{DUMMY3_JAR_BASE64}|${DUMMY3_B64}|g" \
    "${ROOT_DIR}/cloud-init/user-data.yaml" > "${CLOUD_INIT_DIR}/user-data"

# Generate network-config
sed -e "s|{STATIC_IP}|${STATIC_IP}|g" \
    -e "s|{MAC_ADDRESS}|${MAC_ADDR}|g" \
    "${ROOT_DIR}/cloud-init/network-config.yaml" > "${CLOUD_INIT_DIR}/network-config"

# Generate meta-data
sed -e "s/{VMNAME}/${VM_NAME}/g" \
    "${ROOT_DIR}/cloud-init/meta-data.yaml" > "${CLOUD_INIT_DIR}/meta-data"

# Create cloud-init ISO
echo "Creating cloud-init ISO..."
cloud-localds -v \
    --network-config="${CLOUD_INIT_DIR}/network-config" \
    "${CI_ISO}" \
    "${CLOUD_INIT_DIR}/user-data" \
    "${CLOUD_INIT_DIR}/meta-data"

# Clone base image
echo "Cloning base image to ${VM_DISK}..."
qemu-img create -f qcow2 -b "${BASE_IMG}" -F qcow2 "${VM_DISK}" 30G

# Define and start VM
echo "Defining VM ${VM_NAME}..."
virt-install \
    --name "${VM_NAME}" \
    --memory 8192 \
    --vcpus 4 \
    --disk path="${VM_DISK}",format=qcow2,bus=virtio \
    --disk path="${CI_ISO}",format=raw,bus=virtio,readonly=on \
    --network network=s9s-test,mac="${MAC_ADDR}",model=virtio \
    --os-variant ubuntu24.04 \
    --graphics none \
    --console pty,target_type=serial \
    --noautoconsole \
    --import \
    --quiet

echo "VM ${VM_NAME} created and starting..."
echo "  IP: ${STATIC_IP}"
echo "  MAC: ${MAC_ADDR}"
echo "  Profile: ${PROFILE}"
echo "  Resources: 4 vCPU, 8GB RAM, 30GB disk"
echo "  SSH: ssh -i ${SSH_KEY} ubuntu@${STATIC_IP}"