BINARY := ghp
PKG := ./cmd/ghp
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: help build install test vet check fmt tidy outdated update clean

help:
	@echo "Available targets:"
	@echo "  build    - Build binary to bin/$(BINARY)"
	@echo "  install  - Install binary to GOPATH/bin"
	@echo "  test     - Run tests with race detector"
	@echo "  vet      - Run go vet"
	@echo "  check    - Run vet, test, and build"
	@echo "  fmt      - Format code"
	@echo "  tidy     - Tidy go.mod"
	@echo "  outdated - List direct dependencies with newer versions available"
	@echo "  update   - Update dependencies and tidy go.mod"
	@echo "  clean    - Remove build artifacts"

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

outdated:
	@go list -u -m -f '{{if and (not .Indirect) .Update}}{{.Path}}: {{.Version}} -> {{.Update.Version}}{{end}}' all | grep . || echo "All direct dependencies are up to date."

update:
	go get -u ./...
	go mod tidy

clean:
	rm -rf bin/
