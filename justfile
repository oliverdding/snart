set shell := ["bash", "-euo", "pipefail", "-c"]

# List available recipes
default:
    @just --list --unsorted

# Format all Go source files
fmt:
    find . -name '*.go' -not -path './build/*' -not -path './.git/*' -print0 | xargs -0 gofmt -w

# Check Go formatting
fmt-check:
    @files="$(find . -name '*.go' -not -path './build/*' -not -path './.git/*' -print0 | xargs -0 gofmt -l)"; \
    if [ -n "$files" ]; then echo "Unformatted Go files:"; echo "$files"; exit 1; fi

# Tidy go.mod and go.sum
tidy:
    go mod tidy

# Vet the Go code and MyGo UI view code
vet:
    go vet ./...
    go tool mygo vet .

# Run all tests with CGO disabled
test:
    CGO_ENABLED=0 go test -count=1 ./...

# Run live LLM tests using credentials from .env
test-live:
    @test -f .env || { echo "missing .env (LLM_API, API_KEY, LLM_MODEL)" >&2; exit 1; }
    @set -a; source .env; set +a; \
    SNART_LIVE_TEST=1 go test -count=1 ./internal/llm -run TestLive -v; \
    SNART_LIVE_TEST=1 go test -count=1 . -run TestLive -v

# Format check, vet and tests
check: fmt-check vet test

# Cross-compile for Linux and Windows (amd64 and arm64)
cross:
    mkdir -p build/cross
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o build/cross/snart-linux-amd64 .
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o build/cross/snart-linux-arm64 .
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o build/cross/snart-windows-amd64.exe .
    CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -o build/cross/snart-windows-arm64.exe .

# Run the full verification suite including cross-compilation
ci: check cross

# Run the app in MyGo development mode
dev:
    go tool mygo dev

# Package the app for the current platform
build:
    go tool mygo build

# Remove build outputs
clean:
    rm -rf build
