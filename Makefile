BINARY=medula
VERSION=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")

.PHONY: build test clean lint vet run link

build:
	go build -ldflags="-X 'github.com/theSatvik/medula/cmd.Version=$(VERSION)'" -o $(BINARY) .

test:
	go test ./... -v

clean:
	rm -f $(BINARY)
	go clean

lint:
	golangci-lint run ./...

vet:
	go vet ./...

run: build
	./$(BINARY)

install:
	go install ./...

link:
	npm link

.PHONY: fmt
fmt:
	go fmt ./...
