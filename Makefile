BINARY := ghp
PKG := ./cmd/ghp
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: help build install test vet check fmt tidy clean

help:
	@echo "Available targets:"
	@echo "  build   - Build binary to bin/$(BINARY)"
	@echo "  install - Install binary to GOPATH/bin"
	@echo "  test    - Run tests with race detector"
	@echo "  vet     - Run go vet"
	@echo "  check   - Run vet, test, and build"
	@echo "  fmt     - Format code"
	@echo "  tidy    - Tidy go.mod"
	@echo "  clean   - Remove build artifacts"

build:
	go build $(LDFLAGS) -o bin/$(BINARY) $(PKG)

install:
	go install $(LDFLAGS) $(PKG)

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

check: vet test build

fmt:
	go fmt ./...

tidy:
	go mod tidy

clean:
	rm -rf bin/
