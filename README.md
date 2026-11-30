<div align="center">

![drawvault: every diagram, versioned](docs/assets/hero.png)

**A multi-session Excalidraw workspace that saves each diagram where you choose: this browser, a GitHub repo, or Google Drive.**<br>
The state, storage, and sync engine is written in Go and runs in the browser as WebAssembly.
No backend server: your drawings go only to the places you connect.

[![CI](https://github.com/yuseferi/drawvault/actions/workflows/ci.yml/badge.svg)](https://github.com/yuseferi/drawvault/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/yuseferi/drawvault?color=6965db)](https://github.com/yuseferi/drawvault/releases)
[![Go version](https://img.shields.io/github/go-mod/go-version/yuseferi/drawvault)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-6965db)](LICENSE)
[![Live demo](https://img.shields.io/badge/demo-GitHub_Pages-6bb5ff)](https://yuseferi.github.io/drawvault/)

**Go Wasm engine** · **sessions and tags** · **GitHub and Google Drive** · **version history** · **offline** · **no server, no telemetry**

[Try it](https://yuseferi.github.io/drawvault/) · [Quick start](#quick-start) · [Where drawings are saved](#where-drawings-are-saved) · [How it works](#how-it-works) · [Docs](#documentation)

</div>

---

![The drawvault workspace: session sidebar, top bar, and Excalidraw canvas](docs/assets/screenshot-workspace.png)

## Why

Excalidraw is great for thinking, but a browser tab holds only one scene, and diagrams saved
to your Downloads folder drift away from the code they describe. drawvault gives you:

- **Sessions.** Keep as many diagrams as you like, switch between them instantly, and rename
  or delete them from the sidebar. Every change is saved locally 800 ms after you stop drawing.
- **Tags.** Group sessions with tags and filter the sidebar by them.
- **History.** Browse every saved version of a drawing (GitHub commits, Drive revisions)
  and restore any of them.
- **Offline and installable.** Works without a connection and syncs when you're back. Install
  it as an app. Dark mode, auto-sync, and PNG/SVG export are included.
- **Your storage, per drawing.** Keep a drawing in this browser, commit it to a GitHub repo
  (history, diffs, and review for free), or save it to Google Drive. A setup wizard walks
  you through it: connect, pick, done.
- **Safe sync.** Each session shows **Local only**, **Synced**, **Modified**, or
  **Conflict**. drawvault never overwrites a newer remote version. It asks whether to keep
  yours, take theirs, or keep both.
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

## Where drawings are saved

New sessions live in **this browser**. Click **Save to…** in the header to choose a home
for a drawing:

![The Save to… wizard, review step](docs/assets/screenshot-wizard.png)

| Destination | How you connect | What a save does |
|---|---|---|
| **This browser** | Nothing to set up | Saves to IndexedDB on this device |
| **GitHub** | One-time token: drawvault opens GitHub's token page already filled in, and you pick the repo and paste the token. Then choose repo → branch → folder from lists | Commits `<folder>/<name>.excalidraw` with `chore(diagram): update <title> via drawvault` |
| **Google Drive** | **Continue with Google**, then Google's folder picker | Creates or updates `<name>.excalidraw` in that folder |

- The **location chip** in the header shows where the drawing lives. Click it to change the
  location or open the file on GitHub or Drive.
- **Sync** saves a new version. **Pull latest** fetches the remote one.
- **Library** in the sidebar lists the drawings in every connected folder, so you can import
  them with one click.
- **Storage settings** shows the connected accounts and lets you reconnect or disconnect them.

Details: [GitHub sync](docs/github-sync.md) · [Google Drive](docs/google-drive.md) · [Privacy](docs/privacy.md).
The GitHub token is kept in this browser's `localStorage`. Google's token is kept in memory
only.

## How it works

![Architecture: React UI, the window.drawvault promise bridge, the Go Wasm engine, browser storage, and the GitHub API](docs/assets/architecture.png)

```
React (web/src)  ──await window.drawvault.*()──▶  Go Wasm engine (cmd/wasm, internal/)
 Sidebar · TopBar · Wizard · <Excalidraw/>    ├─ internal/workspace  sessions × locations × accounts, conflicts
              ◀── { ok, data, error, code } ──  ├─ internal/session    → localStorage (index) + IndexedDB (scenes)
                                               ├─ internal/accounts   → GitHub tokens (localStorage), Google token (memory)
                                               └─ internal/provider   ← internal/github → api.github.com
                                                                     ← internal/gdrive → googleapis.com
```

- **React only renders.** It holds no persistent state. Every read and write goes through
  `window.drawvault`, a set of Promise-returning functions defined in
  [`web/src/types/drawvault.d.ts`](web/src/types/drawvault.d.ts).
- **Go owns the data.** The engine validates scenes, tracks sync status and conflicts, and
  talks to GitHub and Google Drive with `net/http`, which compiles to `fetch` under
  WebAssembly. Both backends implement one `provider.Provider` interface. Each call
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

- Shared drives in Google Drive
- Dropbox / OneDrive providers
- A `drawvault` CLI that reuses `internal/` to sync diagrams from the terminal
- A TinyGo build for a smaller `.wasm`
- One-click "Sign in with GitHub" (needs a GitHub App and a small token-exchange worker)

## Documentation

| Document | What it covers |
|---|---|
| [Architecture](docs/architecture.md) | Components, data flow, storage layout, design decisions |
| [Bridge API](docs/bridge-api.md) | Every `window.drawvault` method, its arguments, and its result |
| [GitHub sync](docs/github-sync.md) | Token setup, file paths, sync states, conflicts, limits |
| [Google Drive](docs/google-drive.md) | Connecting Drive, permissions, staying signed in, maintainer setup |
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
