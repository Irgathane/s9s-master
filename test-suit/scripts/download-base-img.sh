#!/usr/bin/env bash
# Download Ubuntu 24.04 server cloud-img (qcow2) to base-img/

set -euo pipefail

BASE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../base-img" && pwd)"
IMG_URL="https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img"
IMG_NAME="ubuntu-24.04-server-cloudimg-amd64.qcow2"
IMG_PATH="${BASE_DIR}/${IMG_NAME}"

mkdir -p "${BASE_DIR}"

if [[ -f "${IMG_PATH}" ]]; then
    echo "Base image already exists: ${IMG_PATH}"
    exit 0
fi

echo "Downloading Ubuntu 24.04 cloud-img..."
wget -q --show-progress -O "${IMG_PATH}.tmp" "${IMG_URL}"
mv "${IMG_PATH}.tmp" "${IMG_PATH}"
echo "Downloaded to ${IMG_PATH}"