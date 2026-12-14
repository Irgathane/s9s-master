.PHONY: proto generate build test clean

# Tool versions
PROTOC_VERSION := 25.3
BUF_VERSION := 1.32.0
GO_VERSION := 1.23.0

# Directories
PROTO_DIR := proto
GEN_DIR := gen/proto

# Protobuf generation (local plugins; GOPATH/bin must be on PATH)
proto:
	@export PATH="$$(go env GOPATH)/bin:$$PATH"; \
	which buf >/dev/null || (echo "buf not installed, installing..." && go install github.com/bufbuild/buf/cmd/buf@v$(BUF_VERSION)); \
	buf generate $(PROTO_DIR)

# Alternative using protoc directly
proto-protoc:
	@mkdir -p $(GEN_DIR)
	protoc --proto_path=$(PROTO_DIR) \
		--go_out=$(GEN_DIR) --go_opt=paths=source_relative \
		--go-grpc_out=$(GEN_DIR) --go-grpc_opt=paths=source_relative \
		$(PROTO_DIR)/s9s.proto
	@# Fix import path: move generated files up one level
	@mv $(GEN_DIR)/proto/* $(GEN_DIR)/ 2>/dev/null || true
	@rmdir $(GEN_DIR)/proto 2>/dev/null || true

# Generate all code
generate: proto
	go generate ./...

# Build all
build:
	go build ./...

# Build keygen tool
build-keygen:
	go build -o bin/s9s-keygen ./cmd/s9s-keygen

# Run tests
test:
	go test -v ./...

# Clean generated files
clean:
	rm -rf $(GEN_DIR)
	rm -rf bin/

# Install buf
install-buf:
	go install github.com/bufbuild/buf/cmd/buf@v$(BUF_VERSION)

# Install protoc-gen-* tools
install-protoc-gen:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Tidy dependencies
tidy:
	go mod tidy

# Verify dependencies
verify:
	go mod verify

# Format code
fmt:
	go fmt ./...

# Vet code
vet:
	go vet ./...

# Lint with root config
lint:
	golangci-lint run --config ../../.golangci.yml ./...

# Full check
check: fmt lint test

# Default target
all: generate build test