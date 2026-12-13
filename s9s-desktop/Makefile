# s9s-desktop — pure Go (Fyne) GUI: no HTML/CSS/JS, no GTK/WebKit, no bindings.
# Gates: build + test. The owner runs `make build` then `./bin/s9s-desktop`.

BIN := bin/s9s-desktop

.PHONY: all build run test fmt vet clean

all: build

build: $(BIN)

$(BIN): *.go
	go build -trimpath -o $(BIN) .

run: build
	./$(BIN)

test:
	go test ./...

fmt:
	gofmt -l -w *.go

vet:
	go vet ./...

clean:
	rm -rf bin