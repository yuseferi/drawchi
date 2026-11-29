# GitHub sync

GoExcali stores diagrams as ordinary `.excalidraw` files in a GitHub repository, using the
[REST Contents API](https://docs.github.com/en/rest/repos/contents) straight from your
browser. Nothing goes through a GoExcali server, because there isn't one.

## Set up a token

1. Open <https://github.com/settings/personal-access-tokens/new>.
2. **Resource owner:** you, or the organization that owns the repo. Organizations may need to
   approve fine-grained tokens first.
3. **Repository access:** *Only select repositories*, then pick the diagrams repo.
4. **Permissions → Repository permissions → Contents: Read and write.** Metadata (read) is
   added automatically. Nothing else is needed.
5. Set an expiry you are comfortable with, generate the token, and copy it.

In GoExcali, open **GitHub Settings**, then fill in:

| Field | Example | Default |
|---|---|---|
| Personal access token | `github_pat_…` | — |
| Owner | `acme` | — |
| Repository | `design-docs` | — |
| Branch | `main` | `main` |
| Folder | `docs/diagrams` | `diagrams` |

**Test Connection** calls `GET /repos/{owner}/{repo}` and shows GitHub's error message if it
fails. A 404 usually means the token cannot see the repository. **Save** stores the settings
in this browser.

The branch must already exist. The folder does not need to: the first push creates it.

## What each action does

### Push to GitHub

1. Choose the path: the session's linked `githubPath`, or for a new session
   `<folder>/<slug(title)>.excalidraw`. The slug is lowercase letters and digits joined by
   `-`, so "System Overview v2" becomes `system-overview-v2.excalidraw`, and an empty title
   becomes `untitled.excalidraw`.
2. `GET /repos/{o}/{r}/contents/{path}?ref={branch}` fetches the file's current sha. A 404
   means it is a new file.
3. `PUT /repos/{o}/{r}/contents/{path}` sends the base64-encoded scene, the branch, the sha
   if the file exists, and the commit message `chore(diagram): update <title> via GoExcali`.
4. The session stores the new blob sha and path and becomes **Synced**. The toast links to
   the commit.

### Pull latest

Fetches the linked file from the branch, decodes it, replaces the local scene, and marks the
session **Synced**. The canvas reloads with the remote version. Unpushed local edits are
replaced, but if you had pushed them before, they are still in Git history.

### GitHub Repository list

The sidebar lists `.excalidraw` files directly inside the folder; it does not search
subfolders. Clicking a file pulls it. If a local session is already linked to that path, it
is updated in place. Otherwise a new session is created and named after the file.

## Sync states

| Badge | Meaning |
|---|---|
| **Local only** | Never pushed or pulled |
| **Synced** | The local scene matches the last pushed or pulled version |
| **Modified** | Edited locally since the last push or pull |

The state describes your local copy compared with the **last version GoExcali saw**. GoExcali
does not poll GitHub, so a session can show *Synced* while a teammate has since pushed a
newer version.

## Conflicts and overwrites

GoExcali keeps the model simple, which has these consequences:

- **Last push wins.** Push reads the remote's *current* sha just before writing, so it
  replaces whatever is on the branch, including someone else's newer commit. Their version
  stays in Git history (`git log -- <path>`), but it is no longer the latest. When you
  share a folder, **pull before you push**.
- **Two sessions with the same title** map to the same path on their first push. The second
  push overwrites the first file, and both sessions end up linked to the same path. Give
  sessions distinct titles.
- **Renaming a session does not move the file.** After the first push, the path is fixed.
  To store a session under a new name, rename the file in the repo and pull it, or create a
  new session.
- **Deleting a session never deletes the remote file.**
- **Changing the repo in settings** keeps each session's path. The next push writes the same
  path in the new repo.

Detecting a stale sha and offering a merge or a fork is on the roadmap.

## Limits

- **Files over 1 MB cannot be pulled.** For such files, the Contents API returns metadata
  without content, and GoExcali reports `unsupported GitHub content encoding "none"`.
  Scenes with many embedded images reach this size quickly. You can still push them.
- **API rate limit:** 5,000 requests per hour per token. A push uses two requests, and a pull
  or a list uses one.
- Only github.com is supported. GitHub Enterprise Server would need a configurable API base
  URL. The client already supports one internally (`github.NewClient(baseURL, …)`).

## Troubleshooting

| Message | Likely cause |
|---|---|
| `401 Unauthorized` / `Bad credentials` | Token mistyped, expired, or revoked |
| `403 … Resource not accessible by personal access token` | Token lacks **Contents: Read and write**, or the org has not approved it |
| `404 Not Found` on Test Connection | Wrong owner or repo, or the token is not granted that repo |
| `404` / `No commit found for the ref` on push | The branch does not exist |
| `409 Conflict` on push | The branch moved during the push. Try again |
| `422 … sha wasn't supplied` | Rare race on a brand-new file. Try again |
| `Failed to fetch` | Offline, or an extension blocking `api.github.com` |
