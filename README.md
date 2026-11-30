<div align="center">

![drawvault: every diagram, versioned](docs/assets/hero.png)

**A multi-session Excalidraw workspace that keeps your diagrams in a GitHub repository.**<br>
The state, storage, and sync engine is written in Go and runs in the browser as WebAssembly.
No backend server: your drawings stay in your browser until you push them to your own repo.

[![CI](https://github.com/yuseferi/drawvault/actions/workflows/ci.yml/badge.svg)](https://github.com/yuseferi/drawvault/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/yuseferi/drawvault?color=2f6b4f)](https://github.com/yuseferi/drawvault/releases)
[![Go version](https://img.shields.io/github/go-mod/go-version/yuseferi/drawvault)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-2f6b4f)](LICENSE)
[![Live demo](https://img.shields.io/badge/demo-GitHub_Pages-6bb5ff)](https://yuseferi.github.io/drawvault/)

**Go Wasm engine** · **any number of local sessions** · **push and pull `.excalidraw` files** · **no server, no telemetry**

[Try it](https://yuseferi.github.io/drawvault/) · [Quick start](#quick-start) · [GitHub sync](#sync-with-github) · [How it works](#how-it-works) · [Docs](#documentation)

</div>

---

![The drawvault workspace: session sidebar, top bar, and Excalidraw canvas](docs/assets/screenshot-workspace.png)

## Why

Excalidraw is great for thinking, but a browser tab holds only one scene, and diagrams saved
to your Downloads folder drift away from the code they describe. drawvault gives you:

- **Sessions.** Keep as many diagrams as you like, switch between them instantly, and rename
  or delete them from the sidebar. Every change is saved locally 800 ms after you stop drawing.
- **Git as storage.** Push a session to a folder in any GitHub repo as a standard
  `.excalidraw` file, pull it back on another machine, or import files a teammate committed.
  Each push is a normal commit, so you get history, diffs, and review for free.
- **Clear sync state.** Each session shows **Local only**, **Synced**, or **Modified**, so
  you know what has not been pushed yet.
- **Nothing to host.** It is a static site. Use the hosted copy on GitHub Pages or deploy your
  own fork in one workflow run.

## Quick start

### Use the hosted app

Open **<https://yuseferi.github.io/drawvault/>**, click **New session**, and draw. Sessions
persist in this browser across reloads.

### Run it locally

Requires Go 1.21+ and Node.js 20+.

```sh
git clone https://github.com/yuseferi/drawvault.git
cd drawvault
npm --prefix web ci
make dev          # builds drawvault.wasm, copies wasm_exec.js, starts Vite
```

Open the URL Vite prints (usually <http://localhost:5173>).

### Self-host a static build

Every [release](https://github.com/yuseferi/drawvault/releases) attaches
`drawvault-web_<version>.tar.gz`, a ready-to-serve bundle built for the `/drawvault/` base path.
To build for a different path:

```sh
BASE_PATH=/ make build    # output in web/dist
```

Any static host works, as long as it serves `.wasm` files as `application/wasm`.
See [docs/deployment.md](docs/deployment.md).

## Sync with GitHub

1. Create a [fine-grained personal access token](https://github.com/settings/personal-access-tokens/new)
   limited to the repository you want to use, with **Repository permissions → Contents: Read and write**.
   No other permission is needed.
2. In drawvault, open **GitHub Settings** (the sliders icon in the top bar). Paste the token and
   the repository (`owner/repo` or its github.com URL). Leave the branch empty to use the repo's
   default branch. The folder defaults to `diagrams`.
3. Click **Test Connection**. It checks the token, the repository, the branch, and write access
   separately, and tells you how to fix whichever check fails. Then click **Save**.

| Action | What happens |
|---|---|
| **Push to GitHub** | Commits the active session to `<folder>/<title-slug>.excalidraw` with the message `chore(diagram): update <title> via drawvault`. Later pushes update the same path. |
| **Pull latest** | Replaces the active session with the file on the branch and marks it **Synced**. Only available once a session is linked to a file. Unpushed local edits are replaced. |
| **GitHub Repository** (sidebar) | Lists `.excalidraw` files in the folder. Click one to import it as a session, or to refresh the session already linked to it. |

> [!IMPORTANT]
> Push sends your version even if someone changed the remote file after you last pulled, so
> it can overwrite their change. Git history still has their version. Pull before you push
> when others share the folder. See [docs/github-sync.md](docs/github-sync.md) for the details
> and other limits.

The token is kept in this browser's `localStorage` and is sent only to `api.github.com`.
Read [docs/privacy.md](docs/privacy.md) before you use drawvault on a shared computer.

## How it works

![Architecture: React UI, the window.drawvault promise bridge, the Go Wasm engine, browser storage, and the GitHub API](docs/assets/architecture.png)

```
React (web/src)  ──await window.drawvault.*()──▶  Go Wasm engine (cmd/wasm, internal/)
 Sidebar · TopBar · GithubModal · <Excalidraw/>    ├─ internal/session  → localStorage (index, config)
                ◀── { ok, data, error } ──────     │                    → IndexedDB    (scene JSON)
                                                   └─ internal/github   → api.github.com (fetch)
```

- **React only renders.** It holds no persistent state. Every read and write goes through
  `window.drawvault`, a set of Promise-returning functions defined in
  [`web/src/types/drawvault.d.ts`](web/src/types/drawvault.d.ts).
- **Go owns the data.** The engine validates scenes, tracks sync status, and talks to the
  GitHub Contents API with `net/http`, which compiles to `fetch` under WebAssembly. Each call
  runs in its own goroutine, so the UI thread never blocks.
- **Storage is split by size.** The small session index and the GitHub settings live in
  `localStorage`. Full scenes, including embedded images, go to IndexedDB, which avoids the
  ~5 MB `localStorage` limit.
- **The engine is testable without a browser.** `syscall/js` is used only in
  build-tagged files. On the host, the same logic runs against in-memory storage and an
  `httptest` GitHub server.

More in [docs/architecture.md](docs/architecture.md) and the [bridge API reference](docs/bridge-api.md).

## Commands

| Command | What it does |
|---|---|
| `make dev` | Build the Wasm engine and start the Vite dev server |
| `make wasm` | Copy `wasm_exec.js` from your GOROOT and build `web/public/drawvault.wasm` |
| `make build` | `make wasm` and a production bundle in `web/dist` (`BASE_PATH` sets the Vite base) |
| `make test` | Go tests and `go vet` for the host and for `js/wasm` |
| `make check` | gofmt check, tests, and a full build, as CI runs them |
| `make clean` | Remove build artifacts |

## Releases

Releases are automatic. Pull requests are squash-merged with a
[Conventional Commit](https://www.conventionalcommits.org/) title. After CI passes on `main`,
the release workflow reads the commits since the last tag. `feat:` releases a minor version,
`fix:` and `perf:` release a patch, and other types release nothing. It then tags the
version, publishes a GitHub release with grouped notes and the web bundle, and redeploys
GitHub Pages. See [CONTRIBUTING.md](CONTRIBUTING.md#commits-and-releases).

## Roadmap

- Warn before a push overwrites a newer remote version (compare the stored sha first)
- Files over 1 MB through the Git Blobs API
- A `drawvault` CLI that reuses `internal/` to sync diagrams from the terminal
- A TinyGo build for a smaller `.wasm`
- Optional OAuth device flow instead of a pasted token

## Documentation

| Document | What it covers |
|---|---|
| [Architecture](docs/architecture.md) | Components, data flow, storage layout, design decisions |
| [Bridge API](docs/bridge-api.md) | Every `window.drawvault` method, its arguments, and its result |
| [GitHub sync](docs/github-sync.md) | Token setup, file paths, sync states, conflicts, limits |
| [Deployment](docs/deployment.md) | GitHub Pages, forks, other static hosts, base paths |
| [Privacy](docs/privacy.md) | What is stored where, and what leaves your browser |
| [Contributing](CONTRIBUTING.md) | Setup, checks, commit conventions, releases |
| [Security](SECURITY.md) | Private vulnerability reporting |
| [Changelog](CHANGELOG.md) | User-visible changes |

## Contributing

```sh
make check        # gofmt, go vet (host + wasm), tests, full build
```

Bug reports, small focused pull requests, and documentation fixes are welcome. Start with
[CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE) © [Yusef Mohamadi](https://github.com/yuseferi).
drawvault embeds [Excalidraw](https://github.com/excalidraw/excalidraw) (MIT) and is not
affiliated with or endorsed by the Excalidraw project or GitHub.

If drawvault keeps your diagrams where your code is, a star helps others find it.
