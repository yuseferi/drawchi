# Architecture

drawchi is a static web app made of two parts that talk over a narrow Promise-based bridge:

- a **React + Vite + TypeScript** frontend that only renders, and
- a **Go engine compiled to WebAssembly**, which owns all state, persistence, validation,
  and GitHub sync.

There is no backend. The only network traffic is the static assets and, if you configure
it, calls to `api.github.com`.

![Architecture diagram](assets/architecture.png)

## Repository layout

```text
drawchi/
├── cmd/wasm/main.go             # Wasm entrypoint: registers window.drawchi
├── internal/
│   ├── workspace/               # orchestration: sessions × locations × accounts, sync, conflicts, migration, settings
│   ├── session/                 # session CRUD, validation, tags, locations, sync status
│   │   ├── memory.go            # in-memory KV/BlobStore (host tests)
│   │   └── storage_js.go        # localStorage + IndexedDB adapters (js && wasm only)
│   ├── accounts/                # connected GitHub/Google accounts; GitHub tokens persisted, Google tokens in memory
│   ├── provider/provider.go     # storage-provider interface + classified errors + ConflictError
│   ├── github/                  # provider: Contents/Blobs API; repo/branch/folder pickers; connection checks
│   └── gdrive/                  # provider: Drive v3 REST (drive.file scope)
├── web/
│   ├── public/                  # drawchi.wasm + wasm_exec.js are generated here
│   └── src/
│       ├── App.tsx              # workspace state machine, debounced saves, actions
│       ├── hooks/useGoWasm.ts   # loads wasm_exec.js and the engine, waits for the bridge
│       ├── types/drawchi.d.ts  # the bridge contract
│       ├── google.ts            # lazy-loads Google Identity Services + Picker
│       └── components/          # Sidebar, TopBar, StorageWizard, StorageSettings, Combobox
├── scripts/next-version.sh      # Conventional Commits → next semver
├── .github/workflows/           # CI, PR-title check, release + Pages deploy
└── Makefile
```

## Startup

1. `useGoWasm` injects `wasm_exec.js` (Go's JS runtime shim), resolved against Vite's
   `BASE_URL` so the app works under a sub-path like `/drawchi/`.
2. It fetches `drawchi.wasm` with `WebAssembly.instantiateStreaming`, falling back to
   `instantiate` on an `ArrayBuffer` if the server sends the wrong MIME type.
3. `go.run(instance)` starts `main()`, which builds the API object, assigns it to
   `window.drawchi`, and blocks forever with `select {}` so the callbacks stay alive.
4. The hook polls until `window.drawchi` exists, then the app calls `listSessions()` and
   opens the last active session (remembered in `localStorage` as `goexcali_active_session`).

If any step fails, the app shows an error screen with the hint to run `make wasm`.

## The bridge

Every method on `window.drawchi` returns a `Promise` that always **resolves** with:

```ts
{ ok: boolean; data: T | null; error: string }
```

Domain errors such as a missing session, an invalid scene, or a GitHub 403 come back as
`ok: false` with a message. They never reject, so the UI handles them in one place. The full
method list is in [bridge-api.md](bridge-api.md).

The Go side ([`cmd/wasm/main.go`](../cmd/wasm/main.go)) works the same way for every
method:

1. The exported `js.Func` creates a `new Promise(executor)` and returns it at once.
2. The executor starts a **goroutine** that does the work. This matters because the
   Wasm HTTP layer waits on a JavaScript `fetch` Promise. If it ran on the callback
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
| Connected accounts (GitHub tokens included; Google tokens never) | `localStorage` | `goexcali_accounts` |
| Settings (default location) | `localStorage` | `goexcali_settings` |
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

## Sessions, locations, and sync status

Every session has a `location`: `browser`, a GitHub file (`owner/repo@branch:path`), or a
Google Drive file (`fileId` in `folderId`). The location also stores `rev`, the last remote
revision seen: the blob sha on GitHub, or the file `version` on Drive.

```
         createSession            setLocation                 syncSession push (rev matches)
 (none) ─────────────▶ local ──────────────────▶ local ─────────────────────────────▶ synced
                                                                                      │  ▲
                                                               saveSession (changed)  │  │ push / pull
                                                                                      ▼  │
                                           remote rev ≠ location.rev on push  ◀── modified
                                                        │
                                                        ▼
                                                    conflict ── resolveConflict(keepMine | takeTheirs | saveCopy) ──▶ synced
```

### Providers and conflict detection

`internal/provider` defines one interface: `Read`, `Write(…, baseRev, force)`, and `List`.
`internal/github` and `internal/gdrive` implement it. `Write` is a compare-and-swap:

- **GitHub** sends `sha = baseRev` in the Contents API `PUT`. A 409 or 422 means the file
  moved, so drawchi re-reads it and returns a `ConflictError`. A first write (empty
  `baseRev`) checks that the path doesn't exist yet.
- **Drive** reads the file's `version` and compares it with `baseRev` before the media
  `PATCH`. A first write checks for a file with the same name in the folder.

`force` (Keep mine) skips the comparison. The workspace turns a `ConflictError` into
`syncStatus: "conflict"` and a `SyncResult.conflict` for the UI. Nothing is written until
the user chooses.

GitHub API responses are cacheable for 60 seconds, so every `GET` sends a never-matching
`If-None-Match` header. That puts the browser's fetch into `no-store` mode; otherwise a
stale cached sha would turn writes into false conflicts.

### Accounts

`internal/accounts` stores connected accounts. GitHub tokens are persisted, so a reload
keeps you connected. Google access tokens come from Google Identity Services in the UI via
`setGoogleToken`, live only in memory, and expire after about an hour. A Drive call without
a live token returns `code: "auth_required"`, and the UI shows **Reconnect Google Drive**.

### Migration

On startup the workspace migrates v0.4 data once:

- `goexcali_github_config` becomes a GitHub account plus a default location.
- Sessions with `githubPath` become GitHub locations.
- All other sessions become `browser` locations.

`saveSession` rejects anything that is not JSON with `"type": "excalidraw"`. The canvas
calls it through an 800 ms debounce using Excalidraw's `serializeAsJSON(..., "local")`.
Pending saves are flushed before switching sessions, pushing, or exporting, so no edit is
lost to the debounce window.

## Provider clients

Both clients take an injectable base URL and HTTP client, so the tests run against
`httptest.Server`. The HTTP layer is `internal/httpclient`: `net/http` on the host and
browser `fetch` in Wasm, which keeps `net/http`, `net` and `crypto/tls` out of the Wasm
download. User-facing behavior is described in [github-sync.md](github-sync.md) and
[google-drive.md](google-drive.md).

## Design decisions

- **Go owns state, React renders.** This keeps the engine reusable: a future `drawchi`
  CLI can import `internal/workspace` and the providers with a filesystem-backed `KV`.
- **Results, not rejections.** One envelope type makes error handling uniform and keeps
  Go `error` values out of JavaScript exception semantics.
- **Standard Go, not TinyGo (for now).** The standard toolchain supports `encoding/json`
  fully, and the Wasm build uses browser `fetch` instead of `net/http`. The binary is about
  5.8 MB, or about 1.7 MB gzipped, which a browser caches after the first visit. A TinyGo
  target is on the roadmap.
- **Contents API, with Blobs for large files.** One request to read and one to write, and
  each save produces a readable commit. Files over 1 MB are read through the Git Blobs API.
- **Pasted GitHub token, Google OAuth popup.** GitHub OAuth needs a server-side secret, so
  GitHub uses a fine-grained token created from a pre-filled link. Google Identity Services
  works entirely in the browser, so Drive gets a real sign-in.
