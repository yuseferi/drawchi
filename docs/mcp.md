# Use drawvault from AI agents (MCP)

`drawvault mcp` is a [Model Context Protocol](https://modelcontextprotocol.io) server. It lets
AI agents such as Claude, OpenCode, Codex, and Pi **read, search, create, and edit Excalidraw
diagrams**. Agents describe a diagram as boxes and arrows, and drawvault lays it out and draws
it in Excalidraw's hand-drawn style. The result is a standard `.excalidraw` file that you can
open in the drawvault app, excalidraw.com, VS Code, or Obsidian.

> "Look at this repo and draw its architecture in `diagrams/architecture.excalidraw`."
>
> "Add a Redis cache between the API and Postgres in the checkout diagram."
>
> "Which of our diagrams mention the payments service?"

## 1. Install the `drawvault` binary

Download it for macOS, Linux, or Windows from the
[latest release](https://github.com/yuseferi/drawvault/releases/latest), unpack it, and put
`drawvault` on your `PATH`. Or build it with Go 1.26+:

```sh
go install github.com/yuseferi/drawvault/cmd/drawvault@latest
drawvault version
```

## 2. Pick a mode

| Mode | Command | Good for | Token |
|---|---|---|---|
| **Local folder** (default) | `drawvault mcp` or `drawvault mcp --local docs/diagrams` | Coding agents working in a repo. Diagrams are plain files in your working tree, and you commit them | None |
| **GitHub repo** | `drawvault mcp --repo owner/repo [--branch main] [--dir diagrams]` | Editing a repo's diagrams remotely. Every change is a conflict-safe commit | `GITHUB_TOKEN` / `GH_TOKEN`, or `gh auth token` |

Add `--read-only` to expose only the reading tools. In local mode, the default folder is
`./diagrams`, relative to where the agent starts the server, which is usually your project
root.

For GitHub mode, use a [fine-grained token](https://github.com/settings/personal-access-tokens/new?name=drawvault%20MCP&contents=write)
with **Contents: Read and write** on that repo. If you're logged in to the GitHub CLI, you
don't need to set anything.

## 3. Connect your agent

The examples use local mode. For GitHub mode, swap in `mcp --repo owner/repo` and pass a token
as shown.

### Claude Code

```sh
# this project only (writes .mcp.json, which you can commit for your team)
claude mcp add drawvault --scope project -- drawvault mcp

# all projects, GitHub mode
claude mcp add drawvault --scope user -e GITHUB_TOKEN=github_pat_xxx -- drawvault mcp --repo owner/repo
```

Check it with `claude mcp list`, or with `/mcp` inside Claude Code.

### Claude Desktop

Open **Settings → Developer → Edit Config**, which is `claude_desktop_config.json`
(`~/Library/Application Support/Claude/` on macOS, `%APPDATA%\Claude\` on Windows), and add:

```json
{
  "mcpServers": {
    "drawvault": {
      "command": "/usr/local/bin/drawvault",
      "args": ["mcp", "--local", "/Users/you/Documents/diagrams"]
    }
  }
}
```

Desktop apps don't see your shell's `PATH` or `gh` login. Use the **absolute path** to the
binary (`which drawvault`) and an absolute folder. For GitHub mode, use
`"args": ["mcp", "--repo", "owner/repo"]` and add
`"env": { "GITHUB_TOKEN": "github_pat_xxx" }`. Restart Claude Desktop afterwards.

### OpenCode

Add to `opencode.json` in your project, or to `~/.config/opencode/opencode.json` for all
projects:

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "drawvault": {
      "type": "local",
      "command": ["drawvault", "mcp"],
      "enabled": true
    }
  }
}
```

GitHub mode: `"command": ["drawvault", "mcp", "--repo", "owner/repo"]` and
`"environment": { "GITHUB_TOKEN": "{env:GITHUB_TOKEN}" }`. Verify with `opencode mcp list`.

### Codex (CLI, IDE extension, and app)

```sh
codex mcp add drawvault -- drawvault mcp

# GitHub mode
codex mcp add drawvault --env GITHUB_TOKEN=github_pat_xxx -- drawvault mcp --repo owner/repo
```

Or edit `~/.codex/config.toml`, or `.codex/config.toml` in a trusted project:

```toml
[mcp_servers.drawvault]
command = "drawvault"
args = ["mcp", "--repo", "owner/repo"]
env_vars = ["GITHUB_TOKEN"]   # forward the token from your environment instead of storing it
```

Check it with `codex mcp list`, or `/mcp` in the Codex TUI.

### Pi

```sh
pi mcp add drawvault -- drawvault mcp              # user-level
pi mcp add -l drawvault -- drawvault mcp           # this project (.pi/mcp.json)

# GitHub mode, reading the token from the GitHub CLI each time
pi mcp add drawvault --env GITHUB_TOKEN='!gh auth token' -- drawvault mcp --repo owner/repo
```

Or edit `~/.pi/agent/mcp.json` (user) or `.pi/mcp.json` (project):

```json
{
  "mcpServers": {
    "drawvault": {
      "command": "drawvault",
      "args": ["mcp", "--repo", "owner/repo"],
      "env": { "GITHUB_TOKEN": "${GITHUB_TOKEN}" }
    }
  }
}
```

Run `pi mcp list` to check the connection, or `/mcp` in a session (`/reload` after changes).

### Any other MCP client

Most clients, including Cursor, Windsurf, VS Code, and Zed, take the same shape: a `command` of
`drawvault` and `args` of `["mcp"]`, plus a `GITHUB_TOKEN` environment variable for GitHub
mode. For a client that connects over HTTP, run `drawvault mcp --http :8080`. It listens on
`127.0.0.1` only, at `http://127.0.0.1:8080/mcp`.

## Tools

| Tool | What it does | Writes? |
|---|---|---|
| `describe_spec_format` | Explains the diagram spec format, with an example. Agents should call this first | |
| `list_diagrams` | Lists `.excalidraw` files with size and last change | |
| `read_diagram` | Returns a summary of nodes, arrows, and text. `format`: `summary`, `mermaid` (cheapest for models), `markdown`, or `excalidraw` (raw) | |
| `search_diagrams` | Finds diagrams by title or text inside them | |
| `create_diagram` | Builds a new, auto-laid-out diagram from nodes, edges, and groups | ✏️ |
| `update_diagram` | Edits a diagram: add, remove, relabel, or recolour nodes and edges. Hand-drawn content stays untouched | ✏️ |
| `write_diagram` | Writes raw Excalidraw JSON (validated), for advanced use | ✏️ |
| `diagram_history` | Shows the versions of a diagram: Git commits (GitHub mode, or local folders inside a git repo) | |
| `restore_diagram` | Saves an older version as the newest one | ✏️ |

It also exposes each diagram as a resource (`drawvault://diagram/<path>`), plus a
`diagram_architecture` prompt that asks the agent to inspect the codebase and draw it.

### The diagram spec

```json
{
  "title": "Checkout flow",
  "direction": "LR",
  "nodes": [
    { "id": "web", "label": "Web app", "color": "blue" },
    { "id": "api", "label": "API", "color": "violet", "group": "backend" },
    { "id": "db",  "label": "Postgres", "shape": "ellipse", "color": "green", "group": "backend" }
  ],
  "edges": [
    { "from": "web", "to": "api", "label": "HTTPS" },
    { "from": "api", "to": "db", "style": "dashed" }
  ],
  "groups": [{ "id": "backend", "label": "Backend" }]
}
```

- **Shapes:** `rectangle`, `ellipse`, `diamond`, `text`.
- **Colours:** `blue`, `green`, `red`, `yellow`, `orange`, `violet`, `gray`, `none`.
- **Edge styles:** `solid`, `dashed`, `dotted`.
- **Arrowheads:** `end`, `both`, `none`.

Arrows stay attached to their boxes when you move them later in Excalidraw.

## Safety

- **Local mode** reads and writes only `.excalidraw` files inside the chosen folder. Absolute
  paths and `..` are rejected.
- **GitHub mode** uses the same conflict detection as the app and CLI. If someone changed a
  file since the agent read it, the write is refused and nothing is overwritten. Commits are
  titled `chore(diagram): … via drawvault MCP`.
- Tokens are never logged or returned to the model. Use `--read-only` when an agent should
  only look.

## See the result

- **Local mode:** open the file in drawvault (☰ → **Open**), excalidraw.com, VS Code with
  the Excalidraw extension, or Obsidian.
- **GitHub mode:** in drawvault, the sidebar **Library** for that repo folder lists the new
  diagram. Click to import it, and keep editing by hand.
