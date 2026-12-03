# drawchi CLI

`drawchi` syncs a folder of `.excalidraw` files with a GitHub repository or a Google Drive
folder from your terminal. It uses the same conflict-safe engine as the web app, so it never
overwrites a file that changed remotely since you last synced. That makes it suitable for
scripts, CI, and people who prefer the terminal.

## Install

Download the archive for your platform from the
[latest release](https://github.com/yuseferi/drawchi/releases/latest)
(`drawchi_<version>_<os>_<arch>.tar.gz`; Windows uses `.zip`). Unpack it and put `drawchi`
on your `PATH`.

Or build it from source (Go 1.27+):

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

### Google Drive

Drive uses the `drive.file` scope, so drawchi only sees files it created or that you pick.
Choose it with `--provider gdrive` and a folder:

| Option | Default |
|---|---|
| `--provider gdrive` | `github` |
| `--folder id` | `root` (the folder ID from the Drive URL) |
| `--token token` | A short-lived Google access token, for CI |

### Encrypted drawings

The CLI can sync the same `.excalidraw.enc` files as the web app. Local files stay
plaintext `.excalidraw`; the encrypted form is used only on the remote.

- **Push encrypted:** add `--encrypt` to encrypt every file in that push. The remote name
  becomes `<name>.excalidraw.enc`.
- **Keep encrypted:** once a local file is linked to an encrypted remote file, later pushes
  stay encrypted automatically.
- **Pull/restore:** encrypted remote files are decrypted into the local `.excalidraw` name.
- **Passphrase:** pass `--passphrase` or set `DRAWCHI_PASSPHRASE`. Encryption requires at
  least 10 characters, matching the web vault. A wrong passphrase fails without writing
  anything.

The passphrase is never stored. Local state records which remote name belongs to each local
file, so encrypted and plaintext drawings can coexist in one folder.

For interactive use, drawchi signs in with Google's **device flow** the first time:

1. Create an OAuth client of type **TVs and Limited Input devices** in the
   [Google Cloud console](https://console.cloud.google.com/auth/clients), with the Drive API
   enabled.
2. Pass its client ID with `--google-client-id`, or set `DRAWCHI_GOOGLE_CLIENT_ID`.
   If the client has a secret, pass `--google-client-secret` or set
   `DRAWCHI_GOOGLE_CLIENT_SECRET`.
3. Run a Drive command. drawchi prints a URL and a code; open the URL, enter the code, and
   approve access. The refresh token is cached in your user config directory
   (`$XDG_CONFIG_HOME/drawchi/google-token.json`, mode `0600`) so later commands don't ask
   again. Set `DRAWCHI_CONFIG_DIR` to use a different directory.

For CI, pass a short-lived access token with `--token` or `DRAWCHI_GOOGLE_TOKEN` instead of
caching a refresh token.

## Choosing the repository or folder

| Option | Default |
|---|---|
| `--provider github\|gdrive` | `github` |
| `--repo owner/repo` | The `origin` remote of the git repository in the current directory (GitHub only) |
| `--branch name` | The repository's default branch (GitHub only) |
| `--dir path` | `diagrams`, the remote folder (GitHub only) |
| `--folder id` | `root`, the Drive folder ID (Google Drive only) |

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

After a `pull` or `push`, the CLI records each file's remote revision and a local content
hash in `.drawchi/state.json` in the local folder. On the next `push`, it sends that revision.
If someone changed the file remotely in the meantime, the push writes nothing, reports the
conflict, and exits with code **3**. Run `pull` to take their version, or `push --force` to
keep yours. Either way, the other version stays in GitHub history or Drive revisions.

State is scoped to the provider and target: a GitHub repository/branch/folder or a Drive
folder. The CLI refuses to reuse state for a different target. If `.drawchi` is absent, it
reads `.drawvault/state.json` and writes the migrated state to `.drawchi/state.json` on the
next save.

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

# Google Drive: sign in once, then sync a folder by its Drive ID
export DRAWCHI_GOOGLE_CLIENT_ID=your-client-id.apps.googleusercontent.com
drawchi --provider gdrive --folder 1AbCdEfGhIjKlMnOp pull
drawchi --provider gdrive --folder 1AbCdEfGhIjKlMnOp push

# In CI, use a short-lived Drive access token
DRAWCHI_GOOGLE_TOKEN="$GOOGLE_ACCESS_TOKEN" drawchi --provider gdrive --folder 1AbCdEfGhIjKlMnOp status

# Encrypt a drawing for the remote; later pushes stay encrypted
DRAWCHI_PASSPHRASE='correct horse battery' drawchi --repo acme/architecture push --encrypt
DRAWCHI_PASSPHRASE='correct horse battery' drawchi --repo acme/architecture pull
```

## Limits

- One flat remote folder per local folder; subfolders aren't synced.
- Encrypted drawings use the same passphrase as the web vault. A forgotten passphrase can't
  be recovered.
- Drive listings show at most 500 files, and GitHub repository/branch pickers at most 300.
