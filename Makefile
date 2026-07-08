BINARY     := aicli
MODULE     := github.com/aicli/aicli
BUILD_DIR  := dist
VERSION    := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS    := -ldflags "-X main.Version=$(VERSION) -s -w"

.PHONY: build test lint clean run install

build:
	go build $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY) ./cmd/aicli

run:
	go run ./cmd/aicli $(ARGS)

test:
	go test ./...

test-unit:
	go test ./internal/... ./pkg/...

test-integration:
	go test -tags=integration ./tests/integration/...

lint:
	go vet ./...
	@which staticcheck > /dev/null && staticcheck ./... || true

clean:
	rm -rf $(BUILD_DIR) coverage.txt

install:
	go install $(LDFLAGS) ./cmd/aicli

tidy:
	go mod tidy

.aicli/config.toml:
	@mkdir -p .aicli
	@cp .aicli/config.example.toml .aicli/config.toml 2>/dev/null || true
