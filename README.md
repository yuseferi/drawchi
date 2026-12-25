<div align="center">

![drawchi: every diagram, versioned](docs/assets/hero.png)

### Every diagram, versioned.

**drawchi is a free, open-source Excalidraw workspace that gives every drawing a home:
your browser, your GitHub repo, or your Google Drive.**<br>
No drawchi account. Your drawings go only where you send them.

[![CI](https://github.com/yuseferi/drawchi/actions/workflows/ci.yml/badge.svg)](https://github.com/yuseferi/drawchi/actions/workflows/ci.yml)
[![Go coverage](https://img.shields.io/codecov/c/github/yuseferi/drawchi?style=flat-square&logo=codecov)](https://codecov.io/github/yuseferi/drawchi)
[![Go Reference](https://pkg.go.dev/badge/github.com/yuseferi/drawchi/cmd/drawchi.svg)](https://pkg.go.dev/github.com/yuseferi/drawchi/cmd/drawchi)
[![Release](https://img.shields.io/github/v/release/yuseferi/drawchi?color=6965db)](https://github.com/yuseferi/drawchi/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-6965db)](LICENSE)
[![Works offline](https://img.shields.io/badge/works-offline-6965db)](#works-wherever-you-are)
[![GitHub stars](https://img.shields.io/github/stars/yuseferi/drawchi?style=social)](https://github.com/yuseferi/drawchi/stargazers)

**⭐ If drawchi gives your diagrams a better home, [star it on GitHub](https://github.com/yuseferi/drawchi) to help others find it.**

<a href="https://drawchi.app/"><b>Open drawchi →</b></a>
&nbsp;·&nbsp; [Features](#what-you-get) &nbsp;·&nbsp; [Roadmap](#roadmap) &nbsp;·&nbsp; [How it compares](#how-it-compares) &nbsp;·&nbsp; [FAQ](#faq) &nbsp;·&nbsp; [Docs](#documentation)

</div>

---

Excalidraw is the fastest way to think on a canvas. But the browser tab holds one scene at a
time, and the diagrams you export end up in a Downloads folder, far from the code and documents
they explain.

drawchi keeps all your drawings in one place and saves each one where your work already
lives. Architecture diagrams can sit next to the code in your repo, and workshop sketches in
the team's Drive folder. Quick ideas can stay right in your browser.

## What you get

![The drawchi workspace: sessions with tags in the sidebar, the Excalidraw canvas, and sync status in the header](docs/assets/screenshot-workspace.png)

### Recent updates

- **Clearer save status.** The header now shows **Saved on this device** separately from
  **Saved to GitHub/Google Drive**, with **Retry save** and **Retry sync** when something
  fails.
- **Pinned drawings.** Pin frequently used drawings from their Actions menu to keep them at
  the top of the sidebar and command palette.
- **Compare before restoring.** Version history can show the live drawing beside a saved
  GitHub or Drive revision. On narrow screens, switch between labelled panes.
- **Reusable templates.** Save the current drawing and embedded images as a browser-local
  template from **Drawing templates**, then start independent copies from it.
- **Live rooms (optional).** On sites with a collaboration relay, **Share → Start live room**
  opens an encrypted temporary editing session. Participants get friendly display names,
  distinct cursor colors, and a live presence list. Room edits stay separate until you apply
  them or save a copy.
- **Safer Google Drive access.** drawchi requests only the `drive.file` scope and uses Google
  Picker to choose folders. Import shows both My Drive and shared drives, and Drive sync
  ignores metadata-only version changes.

### Keep every drawing

- **Unlimited drawings.** Switch between them instantly; every stroke autosaves. Thumbnails
  in the sidebar show you each drawing at a glance.
- **Pin favorites.** Pin drawings from the Actions menu so they stay at the top of the
  sidebar and command palette while you work.
- **Start from templates.** Open **Drawing templates** to save a reusable drawing on this
  device and start fresh browser-local copies from it.
- **Find anything.** Press **⌘K / Ctrl+K** to jump to a drawing or a command. Search matches
  titles, tags, and the text inside your drawings.
- **The full Excalidraw editor**: shapes, arrows, text, images, light and dark themes, and
  **shape libraries** from [libraries.excalidraw.com](https://libraries.excalidraw.com),
  shared across all your drawings.

### Save it where you work

| | Where it goes | What you get |
|---|---|---|
| 🖥️ **This browser** | Stored on your device | Zero setup, fully private |
| 🐙 **GitHub** | `<repo>/<folder>/<name>.excalidraw`, committed for you | Diffs, pull requests, and history next to your code |
| ☁️ **Google Drive** | A `.excalidraw` file in the folder you pick | Easy sharing with anyone on Drive |

A step-by-step **Save to…** wizard connects your account and lets you pick the repo, branch,
and folder from lists.

### Share a read-only snapshot

- **Copy a read-only link** to any drawing, even one that only lives in your browser. The
  drawing is compressed into the link itself (the URL fragment), so no server stores it.
- Anyone with the link can open a read-only snapshot and **save a copy** to edit in their own
  workspace. Links can get long for image-heavy drawings; export a file instead when they do.

### Edit together in a live room

On sites with a [collaboration relay](docs/deployment.md#optional-live-collaboration), open
**Share → Start live room**. Guests can edit in Excalidraw using the invite link without
access to your GitHub or Drive account. The room starts with a copy of the drawing; after
ending the room, apply the result to the original draft or save a separate copy.
Each participant gets a friendly generated display name, a distinct cursor color, and a
presence chip in the room bar. Click your own name to change it and everyone in the room
sees the update. Subsequent cloud saves use the usual sync and conflict rules.

### Never lose a version

- **Conflict-safe sync.** drawchi never overwrites a newer version from a teammate or
  another device. You choose **Keep mine**, **Use theirs**, or **Keep both**.
- **Clear save status.** See whether edits are saved on this device and whether they have
  reached GitHub or Drive, and retry a failed save or sync from the header.
- **Version history.** Browse every saved version, from GitHub commits or Drive revisions,
  compare any revision with the current drawing before restoring, and restore the one you
  need.
- **Auto-sync**, if you want it: saves happen on their own a few seconds after you stop
  drawing.
- **Preview images.** drawchi can save an `.svg` or `.png` next to each drawing, so diagrams
  render right inside your README.

### Works wherever you are

- **Offline.** The whole app runs from your device. Draw on a plane, and it syncs when you
  land.
- **Installable.** Add drawchi to your dock or home screen like a native app.
- **Export** to PNG or SVG, or copy a drawing to the clipboard.
- **Back up everything** to a single `.zip` (with one `.excalidraw` file per drawing) and
  restore it on any device. drawchi also asks your browser not to clear its storage
  automatically.

### Lock it down

- **Encryption, optional.** A passphrase protects your stored GitHub token. You can also
  encrypt individual drawings *before* they leave the browser (AES-256-GCM). GitHub or Drive
  then hold only an unreadable `.excalidraw.enc` file. Share the passphrase with teammates who
  should be able to open them.

### Works with AI agents

- **MCP server built in.** Connect Claude, Codex, OpenCode, Pi, or any MCP client, then ask
  it to *"draw this repo's architecture"* or *"add a cache between the API and the
  database"*. Agents describe boxes and arrows, and drawchi lays them out as a real,
  editable Excalidraw diagram. They can also read, search, and edit your existing diagrams.
  [Connect your agent →](docs/mcp.md)

### Also from the terminal

- **`drawchi` CLI.** Pull, push, check status, and browse history of a GitHub repo's or
  Google Drive folder's diagrams from the command line, with the same conflict-safe sync,
  including encrypted `.excalidraw.enc` files. Works in CI too. [CLI guide](docs/cli.md)

<p align="center"><img src="docs/assets/screenshot-wizard.png" alt="The Save to… wizard, review step: repository, branch, folder, and file name" width="720"></p>

## Roadmap

Our first roadmap pass is complete:

- [x] [Show local save and cloud sync status separately](https://github.com/yuseferi/drawchi/issues/24).
- [x] [Make GitHub Pages deployments safe to retry](https://github.com/yuseferi/drawchi/issues/25).
- [x] [Pin frequently used drawings](https://github.com/yuseferi/drawchi/issues/26).
- [x] [Compare the current drawing with a saved revision](https://github.com/yuseferi/drawchi/issues/27) before restoring.
- [x] [Create new drawings from reusable templates](https://github.com/yuseferi/drawchi/issues/28).

Follow the [roadmap tracking issue](https://github.com/yuseferi/drawchi/issues/29)
for progress and discussion about priorities.

## How it compares

| | excalidraw.com | **drawchi** |
|---|:---:|:---:|
| Free, no account needed | ✅ | ✅ |
| Many drawings, organized with tags | — | ✅ |
| Save to your own GitHub repo | — | ✅ |
| Save to your own Google Drive | — | ✅ |
| Version history and restore | — | ✅ |
| Compare revisions before restoring | — | ✅ |
| Reusable drawing templates | — | ✅ (device-local) |
| Works offline, installable | ✅ | ✅ |
| End-to-end encrypted storage | — | ✅ (optional) |
| Command-line sync | — | ✅ |
| AI agents can create and edit diagrams (MCP) | — | ✅ |
| Real-time collaboration | ✅ | ✅ (optional relay) |

drawchi uses the same open-source Excalidraw editor, and the files are standard
`.excalidraw`, so you can open them in Excalidraw, VS Code, or Obsidian at any time.

## Private by design

- **Static workspace.** Your browser talks directly to GitHub or Google. Temporary live
  rooms use an optional relay that forwards encrypted messages and stores no drawings.
- **No analytics, no ads, no tracking.**
- **Access permissions.** GitHub uses a fine-grained token limited to the repos you pick.
  The web app and CLI use Google's `drive.file` scope, so drawchi can only access drawings and folders it creates or that you pick.
- **Your files stay yours.** Everything is a normal file in your browser, repo, or Drive.

Details: [Privacy](docs/privacy.md) · [Privacy policy](https://drawchi.app/privacy.html)

## Get started

1. Open **<https://drawchi.app/>** and start drawing. Nothing to install or
   sign up for.
2. When a drawing should live somewhere else, click **Save to…** and pick GitHub or Google
   Drive.
3. Optional: install it as an app from your browser's address bar.

Guides: [Save an Excalidraw diagram to GitHub](https://drawchi.app/save-excalidraw-to-github.html) · [GitHub sync](docs/github-sync.md) · [Google Drive](docs/google-drive.md)

## FAQ

**Is it really free?**
Yes. drawchi is MIT-licensed open source with no paid tier. The workspace runs on a
static site; a separate relay is only needed when enabling live rooms.

**Can I use my existing `.excalidraw` files?**
Yes. Open a local file from the canvas menu (☰ → **Open**), or import files from your repo
or Drive through the **Library** in the sidebar. drawchi reads and writes standard
Excalidraw files.

**Can my team use it?**
Yes, through the storage you already share. Point everyone at the same repo folder or Drive
folder. drawchi warns about conflicting edits instead of overwriting them, and GitHub adds
review through pull requests.

**Why does GitHub need a token instead of "Sign in with GitHub"?**
GitHub's one-click sign-in requires an authentication backend, and drawchi doesn't run one. The wizard opens
GitHub's token page already filled in, so it takes about 30 seconds, once.

**What happens if I clear my browser?**
Drawings kept only in this browser would be lost, so use **Back up everything** (drawchi
reminds you) or save them to GitHub or Drive. Synced drawings are safe; import them again
from the Library.

**What if I forget my encryption passphrase?**
Encrypted drawings can't be recovered, by design. Nobody, including the developer, can open
them without the passphrase. Encryption is off unless you turn it on.

**Can I host my own copy?**
Yes. Every release includes a ready-to-serve bundle, and any static host works. See
[Deployment](docs/deployment.md).

## Built different

drawchi's engine is written in **Go and compiled to WebAssembly**. It runs inside your
browser and handles sessions, storage, sync, conflict detection, and the GitHub and Drive
APIs. The React interface only draws the screen.

```
React UI  ──await window.drawchi.*()──▶  Go WebAssembly engine
                                            ├─ sessions, tags, history, conflicts
                                            ├─ IndexedDB + localStorage (your device)
                                            └─ providers ── GitHub API · Google Drive API
```

- Every call is a Promise that runs in its own goroutine, so the UI never blocks.
- The same engine runs in Go tests on a regular computer, against simulated GitHub and Drive
  servers. Playwright tests drive the full app in CI.
- Releases are automatic and use semantic versioning, published from Conventional Commits.

Read more: [Architecture](docs/architecture.md) · [Bridge API](docs/bridge-api.md)

### Run it locally

Requires Go 1.27+ and Node.js 20.19+ (or 22.12+).

```sh
git clone https://github.com/yuseferi/drawchi.git && cd drawchi
npm --prefix web ci
make dev        # builds the Wasm engine and starts Vite on http://localhost:5173
```

| Command | What it does |
|---|---|
| `make dev` | Build the engine and start the dev server |
| `make build` | Production bundle in `web/dist` (`BASE_PATH` sets the base path) |
| `make check` | gofmt, `go vet` (host and Wasm), tests, and a full build, as CI runs them |
| `make e2e` | Browser tests against simulated GitHub and Google Drive |

## Roadmap

- Dropbox and OneDrive
- One-click "Sign in with GitHub" (needs a GitHub App and a small token-exchange worker)

Have an idea? [Open a discussion](https://github.com/yuseferi/drawchi/discussions).

## Documentation

| Document | What it covers |
|---|---|
| [GitHub sync](docs/github-sync.md) | Connecting, file paths, sync states, conflicts, limits |
| [Google Drive](docs/google-drive.md) | Connecting Drive, permissions, staying signed in |
| [CLI](docs/cli.md) | Installing and using the `drawchi` command |
| [MCP / AI agents](docs/mcp.md) | Connecting Claude, Codex, OpenCode, Pi; tools and diagram spec |
| [Privacy](docs/privacy.md) | What is stored where, and what leaves your browser |
| [Deployment](docs/deployment.md) | GitHub Pages, forks, other static hosts |
| [Architecture](docs/architecture.md) | Engine, providers, storage, design decisions |
| [Bridge API](docs/bridge-api.md) | Every `window.drawchi` method |
| [Contributing](CONTRIBUTING.md) | Setup, checks, commit conventions, releases |
| [Security](SECURITY.md) | Private vulnerability reporting |
| [Changelog](CHANGELOG.md) | What changed in each release |

## Contributing

Bug reports, ideas, and pull requests are welcome. Start with [CONTRIBUTING.md](CONTRIBUTING.md).

## Support drawchi

drawchi stays free, with no ads and no account required. If it earns a place in your workflow,
you can [sponsor drawchi on GitHub](https://github.com/sponsors/yuseferi).

## License

[MIT](LICENSE) © [Yusef Mohamadi](https://github.com/yuseferi). drawchi builds on
[Excalidraw](https://github.com/excalidraw/excalidraw) (MIT) and is not affiliated with or
endorsed by the Excalidraw project, GitHub, or Google.
