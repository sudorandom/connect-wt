# Dev tools (go, node, buf, golangci-lint, protoc-gen-go, just) are managed
# by mise; run `mise install` once to provision them. See mise.toml.

# Install, generate, build, test, and lint (default)
default: install generate build test lint

# Install npm dependencies for the TypeScript package and the demo page
install:
    npm --prefix ts ci
    npm --prefix demo/web ci

# Regenerate code from protos
generate:
    buf generate
    npm --prefix demo/web run generate

# Order matters here: the demo page bundles the built TypeScript package.
#
# Build the Go packages, the TypeScript package, and the demo page
build:
    go build ./...
    npm --prefix ts run build
    npm --prefix demo/web run typecheck
    npm --prefix demo/web run build

# Run tests
test:
    go test -race -cover ./...
    npm --prefix ts test

# Run the Go benchmarks
bench:
    go test -bench=. -benchmem -run=NONE ./connectwebtransport/...

# Lint Go, protobuf, and TypeScript
lint:
    go vet ./...
    golangci-lint run ./...
    buf lint
    buf format --diff --exit-code
    npm --prefix ts run lint

# Format Go, protobuf, and TypeScript
format:
    golangci-lint fmt
    buf format -w
    npm --prefix ts run format

# No certificate setup is needed; demo/main.go explains how the page
# trusts the server.
#
# Run the demo at http://127.0.0.1:4433
demo: install build
    go run ./demo

# Upgrade Go dependencies except the pinned connect-go v2 pseudo-version
upgrade:
    go get -u -t ./...
    go mod tidy -v
