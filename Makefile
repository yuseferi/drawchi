VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: wasm dev build e2e test test-collaboration fuzz fmt-check check clean

wasm:
	@mkdir -p web/public
	@if [ -f "$(shell go env GOROOT)/lib/wasm/wasm_exec.js" ]; then \
		cp "$(shell go env GOROOT)/lib/wasm/wasm_exec.js" web/public/wasm_exec.js; \
	else \
		cp "$(shell go env GOROOT)/misc/wasm/wasm_exec.js" web/public/wasm_exec.js; \
	fi
	GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o web/public/drawchi.wasm ./cmd/wasm
	@if command -v wasm-opt >/dev/null 2>&1; then \
		set -e; tmp=$$(mktemp web/public/drawchi-opt.XXXXXX); \
		trap 'rm -f "$$tmp"' EXIT; \
		wasm-opt --enable-bulk-memory --enable-nontrapping-float-to-int -Oz web/public/drawchi.wasm -o "$$tmp"; \
		chmod 644 "$$tmp"; \
		mv "$$tmp" web/public/drawchi.wasm; \
	else \
		echo 'wasm-opt not found; using unoptimized Wasm'; \
	fi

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

test-collaboration:
	npm --prefix collaboration-relay test
	node --test web/test/liveCollaboration.test.mjs

FUZZTIME ?= 30s
fuzz:
	@for pkg in ./internal/session ./internal/diagram; do \
		for target in $$(go test $$pkg -list '^Fuzz' | grep '^Fuzz'); do \
			echo "== $$pkg $$target =="; \
			go test $$pkg -run='^$$' -fuzz="^$$target$$" -fuzztime=$(FUZZTIME) || exit 1; \
		done; \
	done

fmt-check:
	@test -z "$$({ gofmt -l cmd internal; } | tee /dev/stderr)"

check: fmt-check test build

clean:
	rm -rf web/public/drawchi.wasm web/public/wasm_exec.js web/public/fonts web/dist
