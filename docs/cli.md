# drawchi CLI

`drawchi` syncs a folder of `.excalidraw` files with a GitHub repository from your terminal.
It uses the same conflict-safe GitHub engine as the web app, so it never overwrites a file
that changed on GitHub since you last synced. That makes it suitable for scripts, CI, and
people who prefer the terminal.

## Install

Download the archive for your platform from the
[latest release](https://github.com/yuseferi/drawchi/releases/latest)
(`drawchi_<version>_<os>_<arch>.tar.gz`; Windows uses `.zip`). Unpack it and put `drawchi`
on your `PATH`.

Or build it from source (Go 1.26+):

```sh
go install github.com/yuseferi/drawchi/cmd/drawchi@latest
```

## Authentication

The CLI looks for a GitHub token in this order and never saves it:

1. `--token <token>`
2. `DRAWCHI_TOKEN`
3. `DRAWVAULT_TOKEN` (legacy fallback)
4. `GITHUB_TOKEN`, then `GH_TOKEN`
5. `gh auth token`, if the [GitHub CLI](https://cli.github.com) is installed and logged in

The token needs **Contents: Read and write** on the repository. A
[fine-grained token](https://github.com/settings/personal-access-tokens/new?name=drawchi%20CLI&contents=write)
limited to that repository is best. In GitHub Actions, the built-in `GITHUB_TOKEN` works if
the workflow has `contents: write`.

## Choosing the repository

| Option | Default |
|---|---|
| `--repo owner/repo` | The `origin` remote of the git repository in the current directory |
| `--branch name` | The repository's default branch |
| `--dir path` | `diagrams`, the remote folder |

## Commands

| Command | What it does |
|---|---|
| `drawchi check` | Checks the token, repository, branch, and write access, with a fix for each failure |
| `drawchi ls` | Lists remote drawings with size and last change |
| `drawchi pull [--force] [dir]` | Downloads all remote drawings into `dir` (default `.`). Refuses to overwrite files you changed locally unless you pass `--force` |
| `drawchi push [--force] [files…]` | Uploads changed drawings (default: every `*.excalidraw`). Each file is checked to be a valid Excalidraw scene first |
| `drawchi status` | Shows each file as in sync, locally modified, remotely changed, or in conflict |
| `drawchi history <file>` | Lists the commits that changed a drawing |
| `drawchi restore <file> <sha>` | Writes an older version of a drawing locally. Run `push` to publish it |
| `drawchi version` / `help` | |

Add `--json` to `ls`, `status`, `history`, or `check` for machine-readable output.

### How conflict detection works

After a `pull` or `push`, the CLI records each file's GitHub blob sha in
`.drawchi/state.json` in the local folder. On the next `push`, it sends that sha. If someone
changed the file on GitHub in the meantime, the push writes nothing, reports the conflict, and
exits with code **3**. Run `pull` to take their version, or `push --force` to keep yours.
Either way, the other version stays in Git history.
If `.drawchi` is absent, the CLI reads `.drawvault/state.json` and writes the migrated
state to `.drawchi/state.json` on the next save.

Commits are titled `chore(diagram): update <name> via drawchi CLI`.

### Exit codes

| Code | Meaning |
|---|---|
| `0` | Success |
| `1` | Error (network, authentication, invalid file, …) |
| `2` | Usage error |
| `3` | Conflict: nothing was written |

## Examples

```sh
# First time: get the team's diagrams
mkdir diagrams && cd diagrams
drawchi --repo acme/architecture pull

# Edit in the web app, VS Code, or Obsidian, then publish
drawchi --repo acme/architecture status
drawchi --repo acme/architecture push

# In CI, report the sync state as JSON
drawchi --repo "$GITHUB_REPOSITORY" --json status
```

## Limits

- GitHub only for now. Google Drive needs an OAuth device flow, which is on the roadmap.
- One flat remote folder per local folder; subfolders aren't synced.
- Encrypted drawings (`.excalidraw.enc`) aren't supported by the CLI yet.
