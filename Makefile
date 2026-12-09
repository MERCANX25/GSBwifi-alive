BINARY := gsbwifi-alive
PKG := ./cmd/gsbwifi-alive
GO ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: all install reinstall update run build test test-race vet fmt lint verify hooks snapshot clean remove dist

all: test build

# Lifecycle
install: hooks

reinstall: clean install

update:
	$(GO) mod tidy

run: build
	./$(BINARY) run

# Build
build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(BINARY) $(PKG)

dist:
	VERSION=$(VERSION) sh scripts/build.sh

# Verification
test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

lint: fmt vet
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; else echo "golangci-lint yok; go vet kullanıldı"; fi

verify:
	@test -z "$$(gofmt -l .)" || { echo "gofmt kontrolü başarısız"; gofmt -l .; exit 1; }
	$(GO) vet ./...
	$(GO) test ./...
	$(GO) test -race ./...
	$(MAKE) build

hooks:
	git config core.hooksPath .githooks
	chmod +x .githooks/pre-commit

snapshot:
	goreleaser release --snapshot --clean

# Cleanup
clean:
	rm -f $(BINARY) $(BINARY).exe
	rm -rf dist

remove: clean
