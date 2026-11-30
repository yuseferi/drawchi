VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: wasm dev build test fmt-check check clean

wasm:
	@mkdir -p web/public
	@if [ -f "$(shell go env GOROOT)/lib/wasm/wasm_exec.js" ]; then \
		cp "$(shell go env GOROOT)/lib/wasm/wasm_exec.js" web/public/wasm_exec.js; \
	else \
		cp "$(shell go env GOROOT)/misc/wasm/wasm_exec.js" web/public/wasm_exec.js; \
	fi
	GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o web/public/drawvault.wasm ./cmd/wasm

dev: wasm
	cd web && npm run dev

build: wasm
	cd web && npm run build

test:
	go test ./...
	go vet ./...
	GOOS=js GOARCH=wasm go vet ./...

fmt-check:
	@test -z "$$({ gofmt -l cmd internal; } | tee /dev/stderr)"

check: fmt-check test build

clean:
	rm -rf web/public/drawvault.wasm web/public/wasm_exec.js web/public/fonts web/dist
