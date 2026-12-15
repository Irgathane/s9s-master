#!/usr/bin/env bash
# Create libvirt isolated network: s9s-test (172.197.29.0/24)

set -euo pipefail

NET_NAME="s9s-test"
NET_XML="/tmp/${NET_NAME}.xml"

cat > "${NET_XML}" <<EOF
<network>
  <name>${NET_NAME}</name>
  <uuid>$(uuidgen)</uuid>
  <forward mode='nat'>
    <nat>
      <port start='1024' end='65535'/>
    </nat>
  </forward>
  <bridge name='virbr-s9s' stp='on' delay='0'/>
  <mac address='52:54:00:9a:8b:7c'/>
  <ip address='172.197.29.1' netmask='255.255.255.0'>
    <dhcp>
      <range start='172.197.29.10' end='172.197.29.20'/>
    </dhcp>
  </ip>
</network>
EOF

# Check if network already exists
if virsh net-info "${NET_NAME}" &>/dev/null; then
    echo "Network ${NET_NAME} already exists"
    virsh net-start "${NET_NAME}" 2>/dev/null || true
    virsh net-autostart "${NET_NAME}" 2>/dev/null || true
else
    echo "Creating libvirt network ${NET_NAME}..."
    virsh net-define "${NET_XML}"
    virsh net-start "${NET_NAME}"
    virsh net-autostart "${NET_NAME}"
fi

echo "Network ${NET_NAME} ready"
virsh net-dumpxml "${NET_NAME}"