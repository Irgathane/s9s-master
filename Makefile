# s9s-master Makefile — coordinates all sub-projects
#
# Each sub-project has its own Makefile for project-specific tasks.
# This Makefile provides cross-project commands.

.PHONY: all build test lint fmt check clean proto generate deb-package

# Sub-project directories
PROJECTS := s9s s9s-core s9s-agent s9s-desktop

# Default target
all: build

# Build all projects
build:
	@for p in $(PROJECTS); do \
		echo "Building $$p..."; \
		$(MAKE) -C $$p build || exit 1; \
	done

# Run tests for all projects
test:
	@for p in $(PROJECTS); do \
		echo "Testing $$p..."; \
		$(MAKE) -C $$p test || exit 1; \
	done

# Lint all projects
lint:
	@for p in $(PROJECTS); do \
		echo "Linting $$p..."; \
		golangci-lint run ./$$p/... || exit 1; \
	done

# Format all projects
fmt:
	@for p in $(PROJECTS); do \
		echo "Formatting $$p..."; \
		gofmt -w -s $$p/ || exit 1; \
	done

# Full check: fmt + lint + test
check: fmt lint test

# Generate protobuf code (s9s-core only)
proto:
	$(MAKE) -C s9s-core proto

# Generate all code
generate: proto

# Build DEB packages
deb-package: build
	@echo "Building DEB packages..."
	@cd s9s-agent && dpkg-buildpackage -us -uc -b || exit 1
	@cd ../s9s-desktop && dpkg-buildpackage -us -uc -b || exit 1
	@echo "DEB packages built successfully"
	@echo "Find .deb files in parent directory: ../*.deb"
	@for p in $(PROJECTS); do \
		$(MAKE) -C $$p generate 2>/dev/null || true; \
	done

# Clean all projects
clean:
	@for p in $(PROJECTS); do \
		echo "Cleaning $$p..."; \
		$(MAKE) -C $$p clean 2>/dev/null || true; \
	done
	rm -f go.work

# Initialize go.work for multi-module development
work:
	go work init $(addprefix ./,$(PROJECTS))

# Install development tools
install-tools:
	go install github.com/bufbuild/buf/cmd/buf@latest
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# Help
help:
	@echo "s9s-master — Multi-project build coordination"
	@echo ""
	@echo "Targets:"
	@echo "  all         Build all projects (default)"
	@echo "  build       Build all projects"
	@echo "  test        Run tests for all projects"
	@echo "  lint        Run golangci-lint on all projects"
	@echo "  fmt         Format all projects with gofmt"
	@echo "  check       Run fmt + lint + test"
	@echo "  proto       Generate protobuf code (s9s-core)"
	@echo "  generate    Generate all code"
	@echo "  clean       Clean all projects"
	@echo "  work        Initialize go.work"
	@echo "  install-tools Install development tools"
	@echo "  help        Show this help"