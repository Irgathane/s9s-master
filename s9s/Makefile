.PHONY: build test fmt vet clean ptycheck

build:
	go build -o s9s .

test:
	go test ./...

fmt:
	gofmt -l -w .

vet:
	go vet ./...

ptycheck: build
	./tools/ptycheck.py

clean:
	rm -f s9s