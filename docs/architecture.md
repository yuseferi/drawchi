# Architecture

drawvault is a static web app made of two parts that talk over a narrow Promise-based bridge:

- a **React + Vite + TypeScript** frontend that only renders, and
- a **Go engine compiled to WebAssembly**, which owns all state, persistence, validation,
  and GitHub sync.

There is no backend. The only network traffic is the static assets and, if you configure
it, calls to `api.github.com`.

![Architecture diagram](assets/architecture.png)

## Repository layout

```text
drawvault/
├── cmd/wasm/main.go             # Wasm entrypoint: registers window.drawvault
├── internal/
│   ├── session/
│   │   ├── manager.go           # session CRUD, validation, sync status, GitHub config
│   │   ├── memory.go            # in-memory KV/BlobStore (host tests)
│   │   └── storage_js.go        # localStorage + IndexedDB adapters (js && wasm only)
│   └── github/sync.go           # GitHub Contents API client: test, list, pull, push
├── web/
│   ├── public/                  # drawvault.wasm + wasm_exec.js are generated here
│   └── src/
│       ├── App.tsx              # workspace state machine, debounced saves, actions
│       ├── hooks/useGoWasm.ts   # loads wasm_exec.js and the engine, waits for the bridge
│       ├── types/drawvault.d.ts  # the bridge contract
│       └── components/          # Sidebar, TopBar, GithubModal
├── scripts/next-version.sh      # Conventional Commits → next semver
├── .github/workflows/           # CI, PR-title check, release + Pages deploy
└── Makefile
```

## Startup

1. `useGoWasm` injects `wasm_exec.js` (Go's JS runtime shim), resolved against Vite's
   `BASE_URL` so the app works under a sub-path like `/drawvault/`.
2. It fetches `drawvault.wasm` with `WebAssembly.instantiateStreaming`, falling back to
   `instantiate` on an `ArrayBuffer` if the server sends the wrong MIME type.
3. `go.run(instance)` starts `main()`, which builds the API object, assigns it to
   `window.drawvault`, and blocks forever with `select {}` so the callbacks stay alive.
4. The hook polls until `window.drawvault` exists, then the app calls `listSessions()` and
   opens the last active session (remembered in `localStorage` as `goexcali_active_session`).

If any step fails, the app shows an error screen with the hint to run `make wasm`.

## The bridge

Every method on `window.drawvault` returns a `Promise` that always **resolves** with:

```ts
{ ok: boolean; data: T | null; error: string }
```

Domain errors such as a missing session, an invalid scene, or a GitHub 403 come back as
`ok: false` with a message. They never reject, so the UI handles them in one place. The full
method list is in [bridge-api.md](bridge-api.md).

The Go side ([`cmd/wasm/main.go`](../cmd/wasm/main.go)) works the same way for every
method:

1. The exported `js.Func` creates a `new Promise(executor)` and returns it at once.
2. The executor starts a **goroutine** that does the work. This matters because `net/http`
   under `js/wasm` waits on a JavaScript `fetch` Promise. If it ran on the callback
   goroutine, it would deadlock the event loop.
3. The result is marshalled with `encoding/json` and handed to `JSON.parse`, so field names
   match the TypeScript types exactly (camelCase `json` tags).
4. A deferred `recover()` turns panics into `ok: false` results, so one bad call cannot kill
   the engine.

GitHub settings cross the bridge as a JSON string (`configJSON`). This keeps argument
conversion trivial and lets Go normalize defaults (`main`, `diagrams`) in one place.

## Storage

| What | Where | Key |
|---|---|---|
| Session index (array of `SessionMeta`) | `localStorage` | `goexcali_sessions_index` |
| GitHub settings, including the token | `localStorage` | `goexcali_github_config` |
| Last active session id (UI only) | `localStorage` | `goexcali_active_session` |
| Full scene JSON per session | IndexedDB `goexcali` → store `scenes` | `goexcali_session_<id>` |

Scenes can contain base64-encoded images and easily exceed `localStorage`'s ~5 MB quota,
so they live in IndexedDB. The index is small and read on every listing, so it stays in
`localStorage`, where reads are synchronous and cheap.

The Go side hides both stores behind two interfaces:

```go
type KV interface        { Get(key string) (string, error); Set(key, value string) error; Delete(key string) error }
type BlobStore interface { Get(key string) (string, error); Set(key, value string) error; Delete(key string) error }
```

`storage_js.go` (build tag `js && wasm`) implements them with `syscall/js`. IndexedDB
requests are event-based, so the adapter wires `onsuccess` and `onerror` to a Go channel
and waits on it. `memory.go` implements the same interfaces with maps for tests. A
`sync.Mutex` in the manager serializes index read-modify-write cycles, because several
bridge calls can be in flight at once.

## Sessions and sync status

```
          createSession                pushToGitHub / pullFromGitHub
  (none) ──────────────▶ local ─────────────────────────────▶ synced
                                                               │  ▲
                                         saveSession (changed) │  │ push / pull
                                                               ▼  │
                                                             modified
```

- `local`: never pushed or pulled (`githubSha` is empty).
- `synced`: the stored scene matches the blob at `githubSha`.
- `modified`: saved locally after the last sync.

`saveSession` rejects anything that is not JSON with `"type": "excalidraw"`. The canvas
calls it through an 800 ms debounce using Excalidraw's `serializeAsJSON(..., "local")`.
Pending saves are flushed before switching sessions, pushing, or exporting, so no edit is
lost to the debounce window.

## GitHub client

`internal/github` is a thin client over the [Contents API](https://docs.github.com/en/rest/repos/contents).
It takes an injectable base URL and `*http.Client`, so tests run against `httptest.Server`.
Behavior, paths, and limits are described in [github-sync.md](github-sync.md).

## Design decisions

- **Go owns state, React renders.** This keeps the engine reusable: a future `drawvault`
  CLI can import `internal/session` and `internal/github` with a filesystem-backed `KV`.
- **Results, not rejections.** One envelope type makes error handling uniform and keeps
  Go `error` values out of JavaScript exception semantics.
- **Standard Go, not TinyGo (for now).** The standard toolchain supports `net/http` and
  `encoding/json` fully. The cost is a large binary of about 10 MB, or about 2.9 MB gzipped,
  which a browser caches after the first visit. A TinyGo target is on the roadmap.
- **Contents API, not the Git Data API.** One request to read and one to write is enough
  for diagrams under 1 MB, and each push produces a readable commit.
