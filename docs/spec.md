Original MVP spec, updated for the drawchi name; historical feature descriptions may differ from the current implementation.

# drawchi — MVP Spec

Multi-session Excalidraw workspace powered by a **Go WebAssembly** state/storage/sync engine and a **React + Vite + TypeScript + Tailwind** frontend.

## 1. Architecture
- Frontend: React + TS + Vite + Tailwind, embedding `@excalidraw/excalidraw`, icons via `lucide-react`.
- Core engine: `GOOS=js GOARCH=wasm go build ./cmd/wasm` → `web/public/drawchi.wasm` (+ Go's `wasm_exec.js`).
- React renders sidebar, top bar, GitHub settings modal, `<Excalidraw />` canvas.
- Go Wasm (`syscall/js`) owns ALL session state, persistence, `.excalidraw` JSON validation/serialization, and GitHub REST sync.
- Go exposes Promise-returning methods on `window.drawchi`. **The exact contract is `../web/src/types/drawchi.d.ts` — it is authoritative.** Every method resolves to `{ ok, data, error }`.

## 2. Layout
```
drawchi/
├── cmd/wasm/main.go            # entrypoint & JS bridge
├── internal/session/manager.go # multi-session CRUD, localStorage + IndexedDB bridge
├── internal/github/sync.go     # GitHub Contents API
├── web/                        # Vite app (public/wasm_exec.js, public/drawchi.wasm generated)
│   └── src/{components/{Sidebar,GithubModal,TopBar}.tsx, hooks/useGoWasm.ts, types/drawchi.d.ts, App.tsx}
├── Makefile                    # make wasm | dev | build
├── go.mod                      # module github.com/yuseferi/drawchi
└── README.md
```

## 3. Go engine
- Every exported func: returns `Promise`, does work in a goroutine (never block JS thread; `net/http` in wasm uses fetch and must not run on the JS callback goroutine).
- Storage: localStorage key `goexcali_sessions_index` (JSON array of SessionMeta) and `goexcali_github_config`; full scene JSON in IndexedDB (db `goexcali`, store `scenes`, key `goexcali_session_<id>`) via JS interop with Promise awaiting in Go.
- Sessions: listSessions, createSession(title), loadSession(id), saveSession(id, sceneJSON) (validate it's JSON with `type: "excalidraw"`; if session has a githubSha and content changed → syncStatus "modified"), renameSession, deleteSession.
- GitHub (`https://api.github.com`, headers `Authorization: Bearer <token>`, `Accept: application/vnd.github+json`, `X-GitHub-Api-Version: 2022-11-28`):
  - testConnection: GET /repos/{owner}/{repo}.
  - listRemoteFiles: GET /repos/{o}/{r}/contents/{dir}?ref={branch}, filter `*.excalidraw`; 404 → empty list.
  - pullFromGitHub(config, path): GET contents, base64-decode (strip newlines), create or update local session keyed by githubPath, store sha, syncStatus "synced".
  - pushToGitHub(config, sessionId): path = session.githubPath or `{dir}/{slug(title)}.excalidraw`; GET for current sha (404 ok); PUT with base64 content, message `chore(diagram): update <title> via drawchi`, branch, sha if exists; update meta sha + "synced". Return `{sha, commitUrl}` (commit.html_url).
- Core logic must be unit-testable on the host (keep `syscall/js` usage behind build-tagged files / interfaces).

## 4. Frontend
- `useGoWasm`: load `wasm_exec.js` (script tag, respect Vite `BASE_URL`), `WebAssembly.instantiateStreaming` with fallback, `go.run`, wait until `window.drawchi` ready; spinner while loading; error state.
- Collapsible left sidebar: "+ New Session"; local sessions with inline rename, delete confirmation, last-edited time, sync badge (Local Only / Synced / Modified); "GitHub Repository" section listing remote `.excalidraw` files with one-click pull.
- Canvas: `<Excalidraw key={activeSession.id} initialData={parsedScene} onChange={debouncedSave} />`, debounce 800ms, `serializeAsJSON(elements, appState, files, "local")` → `saveSession`.
- Top bar: active title, sync status, Push to GitHub, Pull Latest, Export JSON (download), GitHub Settings.
- GitHub modal: PAT (helper text linking https://github.com/settings/personal-access-tokens/new, needs Contents: Read & Write), owner, repo, branch (default main), folder (default diagrams), Test Connection with success/error feedback, Save.
- Remember last active session (localStorage `goexcali_active_session`).

## 5. Build / DX
- Makefile: locate `wasm_exec.js` in `$(go env GOROOT)/lib/wasm` or `misc/wasm`, copy to `web/public/`; `make wasm`, `make dev` (wasm + vite), `make build` (production bundle for GitHub Pages; Vite `base` configurable via env `BASE_PATH`), `make test`.
- README: architecture diagram, setup, GitHub Pages deploy.
- Done when `make wasm`, `go test ./...`, `go vet`, and `npm run build` pass.
