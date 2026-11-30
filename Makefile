VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: wasm dev build e2e test fmt-check check clean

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

e2e:
	VITE_GOOGLE_CLIENT_ID=$${VITE_GOOGLE_CLIENT_ID:-e2e-client} VITE_GOOGLE_API_KEY=$${VITE_GOOGLE_API_KEY:-e2e-key} VITE_GOOGLE_APP_ID=$${VITE_GOOGLE_APP_ID:-123456} $(MAKE) build
	cd e2e && npx playwright test

test:
	go test ./...
	go vet ./...
	GOOS=js GOARCH=wasm go vet ./...

fmt-check:
	@test -z "$$({ gofmt -l cmd internal; } | tee /dev/stderr)"

check: fmt-check test build

clean:
	rm -rf web/public/drawvault.wasm web/public/wasm_exec.js web/public/fonts web/dist
