BINARY := gsbwifi-alive
PKG := ./cmd/gsbwifi-alive
GO ?= go

.PHONY: all build test test-race vet fmt lint hooks snapshot clean

all: test build

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-s -w" -o $(BINARY) $(PKG)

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

hooks:
	git config core.hooksPath .githooks
	chmod +x .githooks/pre-commit

snapshot:
	goreleaser release --snapshot --clean

clean:
	rm -f $(BINARY) $(BINARY).exe
	rm -rf dist
