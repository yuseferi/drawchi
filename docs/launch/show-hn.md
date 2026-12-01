# Show HN

## Title options

1. `Show HN: drawchi – an Excalidraw workspace that saves to your own GitHub repo`
2. `Show HN: A local-first Excalidraw workspace with version history and no server`
3. `Show HN: drawchi – every diagram gets a home, not a Downloads folder`

Pick one. HN rewards specificity over cleverness; option 1 names the tool, the
category, and the differentiator in one line.

## Post body

Excalidraw is the best canvas for thinking, but the browser tab holds one scene
at a time and whatever you export ends up in Downloads, away from the repo or doc
it explains.

drawchi is a workspace around the same editor. Each drawing gets a title, tags,
and a version history, and it's saved to one of three places you already own:
this browser, a GitHub repo, or Google Drive. It's a static site with a Go/WASM
engine in the page, so there's no drawchi server and no account.

What it does that the plain editor doesn't:

- Saves standard `.excalidraw` files into a repo or Drive folder you pick, so they
  open anywhere Excalidraw does, including VS Code and Obsidian.
- Version history, with any revision restored as a normal local copy and pushed
  back when you want it published, plus conflict detection instead of
  last-write-wins when two devices touch the same drawing.
- Optional passphrase encryption for remote copies (AES-GCM, key never leaves the
  browser).
- Tags and full-text search across drawings (Cmd+K).
- Offline: installable PWA, and it keeps working with no connection.
- A CLI and an MCP server, so an AI agent can create and edit the same files.
- New in this release: hover a shape's border to add a connected arrow or
  rectangle Miro-style, and hand-drawn arrows snap to the middle of the edge.

GitHub uses a fine-grained token limited to the repos you choose; Drive uses
`drive.file`, so it only sees files drawchi created or you picked. There is no
analytics and no tracking of any kind, which also means I can't tell you usage
numbers — stars are the only signal I get.

Not trying to be Miro: no real-time collaboration. For live sessions, use
Excalidraw together and keep the files here.

MIT, self-hostable: https://github.com/yuseferi/drawchi
Live: https://drawchi.app

Happy to talk about the GitHub token model, the encryption, or why the sync is
conflict-aware rather than realtime.

## First comment (post immediately)

Three things people usually ask:

**Why not Excalidraw+?** It's good software and I'm not competing with it. The
difference is where the files live. Here they're normal files in your repo or
Drive, with no account, and you can host the whole app yourself.

**Is my GitHub token safe?** It lives in this browser's storage, scoped to the
repos you pick, and is sent only to api.github.com. It never touches a drawchi
server because there isn't one. Losing the browser profile loses the token, not
the drawings.

**Does encryption work with sync?** You can encrypt remote copies with a
passphrase. The browser encrypts before upload, and the passphrase is never sent
anywhere, so a forgotten passphrase means the remote copy stays locked.

## Objections to expect

| Comment | Answer |
|---|---|
| "This is just Excalidraw with a sidebar" | It is the same editor, deliberately. The work is in storage, history, conflicts, encryption, and the CLI/MCP surface. |
| "Why not a real database?" | Because the files are the product. A repo of `.excalidraw` files diffs in git and survives any vendor. |
| "Google Drive scope?" | `drive.file` only. Not full Drive access. |
| "Show the source of X" | Link the file. The Go and React are both in the repo. |
| "Does it phone home?" | No analytics, no telemetry. You can verify in the network tab. |

## Timing

Post Tuesday–Thursday, 08:00–10:00 US Eastern. Reply to every comment for the
first three hours; HN's ranking depends on early engagement.
