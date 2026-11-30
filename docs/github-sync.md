# GitHub sync

drawvault stores diagrams as ordinary `.excalidraw` files in a GitHub repository, using the
[REST Contents API](https://docs.github.com/en/rest/repos/contents) straight from your
browser. Nothing goes through a drawvault server, because there isn't one.

## Set up a token

1. Open <https://github.com/settings/personal-access-tokens/new>.
2. **Resource owner:** you, or the organization that owns the repo. Organizations may need to
   approve fine-grained tokens first.
3. **Repository access:** *Only select repositories*, then pick the diagrams repo.
4. **Permissions → Repository permissions → Contents: Read and write.** Metadata (read) is
   added automatically. Nothing else is needed.
5. Set an expiry you are comfortable with, generate the token, and copy it.

In drawvault, open **GitHub Settings**, then fill in:

| Field | Example | Default |
|---|---|---|
| Personal access token | `github_pat_…` | — |
| Repository | `acme/design-docs` or `https://github.com/acme/design-docs` | — |
| Branch | `main` | the repository's default branch |
| Folder | `docs/diagrams` | `diagrams` |

After you paste a valid token, **Repository**, **Branch**, and **Folder** autocomplete:

- Repository lists the repos the token can access, most recently pushed first. Private
  repos have a lock icon, and repos the token can only read are marked *read-only*.
- Branch lists the repo's branches. Leave it empty to use the default branch.
- Folder lists existing folders, starting with the ones that already contain drawings.
  A name that doesn't exist yet is fine; the first push creates it.

You can still type or paste any value. If the repo you want is missing from the list, the
token can't access it. See [Troubleshooting](#troubleshooting).

**Test Connection** runs four checks and shows the result of each one:

| Check | Request | Fails when |
|---|---|---|
| Token | `GET /user` | The token is mistyped, expired, or revoked |
| Repository | `GET /repos/{owner}/{repo}` | The token cannot see the repo. Usually it was created for *selected repositories* that don't include this one, or an organization has not approved it |
| Branch | `GET /repos/{owner}/{repo}/branches/{branch}` | The branch doesn't exist. drawvault offers to switch to the default branch |
| Write access | `POST /repos/{owner}/{repo}/git/blobs` | The token has only read access to Contents |

The write check uploads a tiny unreferenced blob (`drawvault connection check`). No commit or
branch points to it, so it never appears in the repo, and GitHub eventually removes it.

If the repository has no commits yet, the branch and write checks are marked as verified on
first push. The first push creates the branch. The folder doesn't need to exist either.

**Save** stores the settings in this browser. If the test found a problem, you can still save.

## What each action does

### Push to GitHub

1. Choose the path: the session's linked `githubPath`, or for a new session
   `<folder>/<slug(title)>.excalidraw`. The slug is lowercase letters and digits joined by
   `-`, so "System Overview v2" becomes `system-overview-v2.excalidraw`, and an empty title
   becomes `untitled.excalidraw`.
2. `GET /repos/{o}/{r}/contents/{path}?ref={branch}` fetches the file's current sha. A 404
   means it is a new file.
3. `PUT /repos/{o}/{r}/contents/{path}` sends the base64-encoded scene, the branch, the sha
   if the file exists, and the commit message `chore(diagram): update <title> via drawvault`.
4. The session stores the new blob sha and path and becomes **Synced**. The toast links to
   the commit.

Tags are written under `drawvault.tags`. On pull, those tags take precedence; if absent,
older diagrams using `goexcali.tags` are still supported. Pushing removes stale legacy tags
while preserving any unrelated metadata.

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

The state describes your local copy compared with the **last version drawvault saw**. drawvault
does not poll GitHub, so a session can show *Synced* while a teammate has since pushed a
newer version.

## Conflicts and overwrites

drawvault keeps the model simple, which has these consequences:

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
  without content, and drawvault reports `unsupported GitHub content encoding "none"`.
  Scenes with many embedded images reach this size quickly. You can still push them.
- **API rate limit:** 5,000 requests per hour per token. A push uses two requests, and a pull
  or a list uses one. Autocomplete uses a few more each time the settings open, and caches
  them for about a minute.
- Only github.com is supported. GitHub Enterprise Server would need a configurable API base
  URL. The client already supports one internally (`github.NewClient(baseURL, …)`).

## Troubleshooting

| Message | Likely cause |
|---|---|
| Token check fails / `401` | Token mistyped, expired, or revoked. Create a new one |
| Repository check fails / `404` | Wrong owner or repo, or the token can't see it. Edit the token: **Repository access → Only select repositories** and add the repo. Repos created after the token are not included automatically. Private org repos may also need the org to approve fine-grained tokens |
| Branch check fails / `No commit found for the ref` | The branch doesn't exist. Leave **Branch** empty to use the default branch (older repos often use `master`) |
| Write check fails / `403 … needs Contents: Read and write` | The token is read-only. Edit it: **Repository permissions → Contents: Read and write** |
| `409 Conflict` on push | The branch moved during the push. Try again |
| `422 … sha wasn't supplied` | Rare race on a brand-new file. Try again |
| `Failed to fetch` | Offline, or an extension blocking `api.github.com` |
