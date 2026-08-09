
# nereida — common build/test tasks.

# Minimum macOS the produced binary targets.
export MACOSX_DEPLOYMENT_TARGET ?= 11.0

# ./... also discovers Go sources shipped inside npm dependencies.
GO_PACKAGES := $(shell go list ./... | grep -v '/frontend/node_modules/')

.PHONY: build build-amd64 build-arm64 build-universal build-mcp dev test test-go test-frontend test-integration frontend-build lint vulncheck vet fix-check fix clean

# Default build for the host architecture.
build:
	wails build

# Standalone MCP server (stdio adapter over core).
build-mcp:
	go build -o build/bin/nereida-mcp ./cmd/nereida-mcp

# Intel macOS (amd64).
build-amd64:
	wails build -platform darwin/amd64

# Apple Silicon macOS (arm64).
build-arm64:
	wails build -platform darwin/arm64

# Single binary that runs natively on both Intel and Apple Silicon.
build-universal:
	wails build -platform darwin/universal

# Live-reload dev mode (Vite HMR + Go rebuilds).
dev:
	wails dev

# Run every test suite.
test: test-go test-frontend

# Build the embeddable frontend assets that main.go //go:embed-s.
frontend-build:
	cd frontend && npm ci && npm run build

test-go: frontend-build
	go test -v $(GO_PACKAGES)

test-frontend:
	cd frontend && npm test

# Integration tests against a real API server (envtest) and a live cluster.
test-integration:
	go test -v -tags=integration ./tests/...

# Real-data UI tests: drives the live Wails app at the `wails dev` frontdoor against a running minikube.
test-ui-realdata:
	cd frontend && npm run test:e2e:realdata

# Type/template/a11y diagnostics + unit tests + production build.
check-frontend:
	cd frontend && npm run check && npm test && npm run build

lint:
	golangci-lint run

# Scan Go dependencies and reachable code for known vulnerabilities.
vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@latest $(GO_PACKAGES)

vet:
	go vet $(GO_PACKAGES)

# Preview the fixes `go fix` suggests as a unified diff, without touching files.
# Exits non-zero when there are pending fixes, so it doubles as a CI gate.
fix-check:
	go fix -diff $(GO_PACKAGES)

# Apply the suggested fixes in place.
fix:
	go fix $(GO_PACKAGES)

checks:
	golangci-lint run
	go run golang.org/x/vuln/cmd/govulncheck@latest $(GO_PACKAGES)
	go fix -diff $(GO_PACKAGES)
	cd frontend && npm run lint

clean:
	rm -rf build/bin
