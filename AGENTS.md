# AGENTS.md

Guidance for AI coding agents working **on** this repository. To **use** drawchi from an
agent (read, create, or edit diagrams), see [docs/mcp.md](docs/mcp.md).

## Layout

| Path | What lives there |
|---|---|
| `cmd/wasm` | Wasm entrypoint; registers every `window.drawchi` method |
| `cmd/drawchi` | CLI and MCP server entrypoint (`drawchi mcp`) |
| `internal/workspace` | Sessions × locations × accounts: sync, conflicts, history, backup, vault |
| `internal/session` | Session index, scenes, tags, search, thumbnails, library (browser storage via KV/BlobStore) |
| `internal/accounts`, `internal/vault` | Connected accounts; passphrase vault (PBKDF2 + AES-GCM) |
| `internal/provider` | Storage-provider interface and classified errors. `internal/github` and `internal/gdrive` implement it |
| `internal/httpclient` | HTTP abstraction: `net/http` on host, browser `fetch` in Wasm (keeps `net/http` out of the Wasm build) |
| `internal/diagram` | Pure-Go Excalidraw builder, summarizer, and editor (used by MCP) |
| `internal/cli`, `internal/mcpserver` | CLI commands and MCP tools |
| `web/src` | React UI. `web/src/types/drawchi.d.ts` is **the** bridge contract |
| `e2e/` | Playwright tests against mocked GitHub and Drive |

## Rules

- **Contracts first.** Change `web/src/types/drawchi.d.ts`, the Go implementation, and
  `docs/bridge-api.md` together. `internal/provider/provider.go` and `internal/diagram/diagram.go`
  are shared contracts too.
- **`syscall/js` only in `*_js.go` files** with the `js && wasm` build tag. Everything else
  must be testable on the host.
- **Bridge methods resolve, never reject.** Return Go errors; the bridge maps them to
  `{ok:false, error, code}` using `provider.Code`.
- **No new Go dependencies in the Wasm build.** `go list -deps ./cmd/wasm` must not grow
  without reason, because every package adds download size. CLI-only dependencies such as the
  MCP SDK are fine.
- **Never call real GitHub or Google in tests.** Use `httptest` for Go and the mocks in `e2e/`
  for Playwright.
- **Browser storage keys keep the legacy `goexcali_` prefix.** Renaming them would lose user
  data.
- Never commit tokens, `.env.local`, or real user diagrams.

## Checks

```sh
make check   # gofmt, go vet (host + wasm), go test, full build
make e2e     # Playwright (set PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH to use a local Chrome)
```

## Commits

Use Conventional Commits (`feat:`, `fix:`, `docs:` …). The PR title becomes the squash commit,
and the release workflow derives the version from it. Add user-visible changes to
`CHANGELOG.md` under **Unreleased**.
