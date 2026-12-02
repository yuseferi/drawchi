# GitHub sync

drawchi can save each drawing as an ordinary `.excalidraw` file in a GitHub repository,
using the [REST Contents API](https://docs.github.com/en/rest/repos/contents) straight from
your browser. Every save is a normal commit, so you get history, diffs, and pull-request
review for free. Nothing goes through a drawchi server, because there isn't one.

## Connect GitHub (once)

Click **Save to…** and choose **GitHub**. If no GitHub account is connected yet, the wizard
walks you through three steps:

1. **Create a token for drawchi.** This opens GitHub's fine-grained token page with the
   name, description, **Contents: Read and write**, and a 90-day expiry already filled in.
   You choose one thing yourself: under **Repository access**, select the repository (or
   repositories) for your drawings. GitHub doesn't allow links to preselect repositories.
2. **Need a new repo?** This optional link opens github.com/new with a private
   `my-drawings` repo suggested. Create the repo *before* the token, or add it to the
   token afterwards, because tokens don't automatically include repos created later.
3. **Paste the token.** drawchi checks it immediately and shows your GitHub account.

A static site can't do a full "Sign in with GitHub": GitHub's OAuth requires a server-side
secret, and its device flow can't be called from a browser. A pasted fine-grained token is
the least-privilege option that works without a server.

## Choose where the drawing goes

The next steps are pickers, with nothing to type:

| Step | What you pick | Notes |
|---|---|---|
| Repository | From the repos the token can access | Private repos show a lock. Repos the token can only read are marked *read-only*. You can still paste a URL |
| Branch | From the repo's branches | The default branch is preselected. The step is skipped when there's only one branch |
| Folder | From existing folders, with drawing counts | The folder with the most drawings is preselected. A new folder is created on first save |
| File name | Suggested from the title, for example `system-overview.excalidraw` | Editable |
| Review | Check the details, then **Save here** | drawchi runs the token, repo, branch, and write checks first and suggests fixes |

The write check uploads a tiny unreferenced blob (`drawchi connection check`). No commit or
branch points to it, so it never appears in the repo, and GitHub eventually removes it.

## Day to day

- **Sync** commits the current version to the same path with the message
  `chore(diagram): update <title> via drawchi`.
- **Pull latest** replaces the local copy with the version on the branch.
- **Library → <repo folder>** in the sidebar lists the `.excalidraw` files in that folder.
  Click one to open it as a session, already linked to its file.
- The **location chip** in the header lets you **Change location…**, **Open on GitHub**, or
  **Move to this browser**.
- Tags travel with the file, in a top-level `drawchi` object (`{"tags": […]}`) that
  Excalidraw ignores. Older diagrams that use `drawvault.tags` or `goexcali.tags` are still read correctly.

## Sync states

| Badge | Meaning |
|---|---|
| **Local only** | Not written to its location yet |
| **Synced** | The local copy matches the last version drawchi wrote or read |
| **Modified** | Edited locally since then |
| **Conflict** | Someone changed the remote file since your last sync. Nothing was overwritten |

## Conflicts

Every save sends the sha of the version you last synced. If the file on GitHub has changed
since then, for example because a teammate pushed or you edited on another computer,
drawchi writes nothing and asks what to do:

| Choice | Result |
|---|---|
| **Keep mine** | Your version becomes the new commit. Theirs stays in Git history |
| **Use theirs** | Your local copy is replaced by the remote version |
| **Keep both** | Your version is saved as a new session, "<title> (my copy)", in this browser, and this session takes the remote version |

The same check applies the first time you save to a path that already exists. drawchi
never silently overwrites a file it didn't write.

Other behavior to know:

- **Use one tab at a time.** Each tab runs its own engine over the same browser storage, so
  editing the same drawing in two tabs can overwrite changes. drawchi warns when it's open
  in another tab.

- **Renaming a session doesn't move the file.** Use **Change location…** to save it under a
  new name.
- **Deleting a session never deletes the remote file.**
- **Disconnecting an account** keeps each session's location. Syncing asks you to connect
  again.

## Limits

- **Large files** (over 1 MB, usually because of embedded images) are read through the Git
  Blobs API, up to GitHub's 100 MB file limit.
- **API rate limit:** 5,000 requests per hour per token. A push uses two requests, and a pull
  or a list uses one. The pickers use a few more each time the wizard opens, and caches
  them for about a minute.
- The repository and branch pickers show at most 300 entries (three pages of 100).
  Repositories are sorted most recently pushed first.
- Only github.com is supported. GitHub Enterprise Server would need a configurable API base
  URL. The client already supports one internally (`github.New(baseURL, …)`).

## Troubleshooting

| Message | Likely cause |
|---|---|
| Token check fails / `401` | Token mistyped, expired, or revoked. Create a new one |
| Repository check fails / `404` | Wrong owner or repo, or the token can't see it. Edit the token: **Repository access → Only select repositories** and add the repo. Repos created after the token are not included automatically. Private org repos may also need the org to approve fine-grained tokens |
| Branch check fails / `No commit found for the ref` | The branch doesn't exist. Pick the default branch in the wizard (older repos often use `master`) |
| Write check fails / `403 … needs Contents: Read and write` | The token is read-only. Edit it: **Repository permissions → Contents: Read and write** |
| **Conflict** badge after Sync | Someone changed the file. Choose Keep mine, Use theirs, or Keep both |
| Account shows **Invalid** in Storage settings | The token expired or was revoked. Create a new one with the wizard's link and paste it |
| `Failed to fetch` | Offline, or an extension blocking `api.github.com` |
