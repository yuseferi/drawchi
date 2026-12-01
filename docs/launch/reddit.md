# Reddit

One post per subreddit, rewritten for what that community actually cares about.
Do not cross-post the same text; the tone mismatch gets flagged as spam.

## r/Excalidraw

**Title:** I built a workspace around Excalidraw that keeps every drawing in your own GitHub repo or Drive

Excalidraw is where I think, but after a few months my diagrams were spread across
browser tabs and Downloads folders with names like `Untitled-4.excalidraw`.

So I built drawchi: the same editor, wrapped in something that treats drawings as
files. Each drawing has a title, tags, and history, and lives in this browser, a
GitHub repo, or a Google Drive folder you choose. The files stay standard
`.excalidraw`, so they open in Excalidraw, VS Code, or Obsidian.

It also works offline (installable PWA), has full-text search, optional
passphrase encryption for the remote copy, and an MCP server so agents can edit
the same drawings.

No account, no server, no analytics. MIT.
https://drawchi.app — code: https://github.com/yuseferi/drawchi

New this week: hovering a shape's border now offers an arrow or a connected
rectangle, and hand-drawn arrows snap to the middle of the edge they bind to.

Happy to hear what's missing for your workflow.

## r/selfhosted

**Title:** drawchi – self-hosted Excalidraw workspace that syncs to your own GitHub or Drive (static site, Go/WASM)

If you want Excalidraw with persisted, versioned drawings but not another SaaS
account, this may fit. drawchi is a static site: a Go engine compiled to
WebAssembly in the page, talking directly to GitHub or Google from the browser.
There is no drawchi server to run, no database, and nothing to migrate.

Deploy it like any static build (the repo has a `web/dist` folder and a
`docs/deployment.md`), point it at your own GitHub token or Drive account, and
the drawings live in your repo or folder, encrypted if you want.

- Storage you control: repo of `.excalidraw` files, normal git history
- Optional AES-GCM encryption for remote copies
- Works offline, installable
- CLI for scripted sync, MCP server for agents
- MIT

https://github.com/yuseferi/drawchi

Known limits: no real-time collaboration, and the GitHub token is per-browser, so
each device connects separately. Both are deliberate.

## r/opensource

**Title:** drawchi: an MIT Excalidraw workspace with version history, conflict-safe sync and an MCP server

I wanted a place to keep diagrams next to the code they describe. drawchi stores
standard `.excalidraw` files in a GitHub repo or Drive, keeps revisions, detects
conflicts instead of overwriting, and can encrypt remote copies. The app is a
static build with a Go/WASM engine; the Go side owns storage, sessions, and
conflict resolution, the React side is the UI.

Things that might be interesting to read: `internal/workspace` (sync, conflicts,
history), `internal/vault` (PBKDF2 + AES-GCM), and `internal/mcpserver` (the agent
surface).

Tests are Go unit tests plus Playwright against mocked GitHub and Drive, so
nothing hits real APIs in CI.

https://github.com/yuseferi/drawchi — contributions and issues welcome, especially
storage-provider edge cases.

## r/privacy

**Title:** A diagramming workspace with no server, no account, no analytics — files in your own repo

drawchi is an Excalidraw-based drawing app that stores everything in places you
already control: this browser's IndexedDB, a GitHub repo, or Google Drive. No
drawchi server exists, so no drawing or token passes through a third-party
backend.

- No analytics, no telemetry, no ads, no third-party scripts
- GitHub: fine-grained token, scoped to the repos you select, sent only to GitHub
- Drive: `drive.file`, so drawchi only sees files it made or you picked
- Optional passphrase encryption before upload; the key never leaves the browser
- MIT and self-hostable, so you don't have to trust the hosted copy

https://drawchi.app — https://github.com/yuseferi/drawchi

The honest caveat: hosting still sees an ordinary HTTPS request for a static
file, and GitHub or Google see the traffic they'd see from any client.

## Posting rules to respect

- Check each subreddit's self-promotion rules; some require a comment history
  before a tool post.
- Post from your own account, not a project account.
- Answer every technical question in the thread; do not link-drop and leave.
- Space posts at least two days apart; do not post the same day as HN.
