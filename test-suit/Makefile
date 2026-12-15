# test-suit Makefile
# M13.1: VM test infrastructure for s9s

ROOT_DIR := $(CURDIR)
SCRIPTS := $(ROOT_DIR)/scripts
BASE_IMG_DIR := $(ROOT_DIR)/base-img
TESTING_VMS_DIR := $(ROOT_DIR)/testing-vms

# VM definitions: name | static IP | profile | MAC (auto-derived)
VM1_NAME := vm1-java
VM1_IP := 172.197.29.10
VM1_PROFILE := java

VM2_NAME := vm2-docker-java
VM2_IP := 172.197.29.11
VM2_PROFILE := docker-java

.PHONY: all base-img vms-create vms-up vms-down vms-destroy vms-status gen-hosts-toml desktop clean help

all: help

help:
	@echo "s9s test-suit (M13.1) - VM Test Infrastructure"
	@echo ""
	@echo "Targets:"
	@echo "  base-img          Download Ubuntu 24.04 cloud-img"
	@echo "  build-jars        Build dummy Java service JARs"
	@echo "  setup-net         Create libvirt network s9s-test (172.197.29.0/24)"
	@echo "  vms-create        Create VMs from base image (clones + cloud-init)"
	@echo "  vms-up            Start all VMs and wait for SSH"
	@echo "  vms-down          Gracefully shutdown all VMs"
	@echo "  vms-destroy       Destroy VMs and delete disks"
	@echo "  vms-status        Show VM states"
	@echo "  gen-hosts-toml    Generate desktop hosts.toml from running VMs"
	@echo "  desktop           Launch s9s-desktop with generated hosts.toml"
	@echo "  clean             Remove all VMs, disks, and generated files"
	@echo ""

# Base image
base-img:
	$(SCRIPTS)/download-base-img.sh

# Build Java JARs
build-jars:
	$(SCRIPTS)/build-java-services.sh

# Libvirt network
setup-net:
	$(SCRIPTS)/setup-libvirt-network.sh

# Create VMs (clone base, generate cloud-init, define)
vms-create: base-img build-jars setup-net
	@echo "Creating VMs..."
	$(SCRIPTS)/create-vm.sh $(VM1_NAME) $(VM1_IP) $(VM1_PROFILE)
	$(SCRIPTS)/create-vm.sh $(VM2_NAME) $(VM2_IP) $(VM2_PROFILE)

# Start VMs
vms-up: vms-create
	$(SCRIPTS)/start-vms.sh

# Stop VMs gracefully
vms-down:
	$(SCRIPTS)/stop-vms.sh

# Destroy VMs completely
vms-destroy:
	$(SCRIPTS)/destroy-vms.sh

# Show VM status
vms-status:
	@for vm in $(VM1_NAME) $(VM2_NAME); do \
		state=$$(virsh domstate $$vm 2>/dev/null || echo "undefined"); \
		echo "$$vm: $$state"; \
	done

# Generate hosts.toml for desktop
gen-hosts-toml:
	$(SCRIPTS)/gen-hosts-toml.sh > $(ROOT_DIR)/hosts.toml
	@echo "Generated $(ROOT_DIR)/hosts.toml"

# Launch desktop with generated hosts.toml
desktop: gen-hosts-toml
	cd $(ROOT_DIR)/../../s9s-desktop && CGO_LDFLAGS="-L$$HOME/lib" go build -o /tmp/s9s-desktop .
	/tmp/s9s-desktop --config $(ROOT_DIR)/hosts.toml

# Clean everything
clean: vms-destroy
	rm -rf $(BASE_IMG_DIR)/*
	rm -rf $(TESTING_VMS_DIR)/*
	rm -f $(ROOT_DIR)/hosts.toml