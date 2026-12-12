.PHONY: build test fmt vet clean

build:
	go build -o bin/s9s-agent .

test:
	go test ./...

fmt:
	gofmt -l -w .

vet:
	go vet ./...

clean:
	rm -rf bin/