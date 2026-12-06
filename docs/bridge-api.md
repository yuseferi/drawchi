# Bridge API reference

The Go engine registers `window.drawchi` once the Wasm module starts. The contract is
[`web/src/types/drawchi.d.ts`](../web/src/types/drawchi.d.ts). If this page and that
file disagree, the file wins. `window.drawvault` is a deprecated alias retained for one
release; the older `window.goexcali` alias has been removed.

Every method returns a `Promise<Result<T>>`. It resolves even for domain errors and never
rejects:

```ts
interface Result<T> { ok: boolean; data: T | null; error: string; code: ErrorCode }
type ErrorCode = "" | "auth_required" | "not_found" | "forbidden" | "rate_limited" | "network" | "invalid_input" | "locked" | "bad_passphrase";
```

`code` tells the UI how to react. For example, on `auth_required` it asks you to reconnect
the account and then retries. `error` is the message to show.

## Core types

```ts
type SyncStatus   = "local" | "synced" | "modified" | "conflict";
type ProviderKind = "browser" | "github" | "gdrive";

interface Location {            // fields that don't apply to the provider are ""
  provider: ProviderKind; accountId: string;
  owner: string; repo: string; branch: string; path: string;       // github
  fileId: string; folderId: string; folderName: string; name: string; // gdrive
  rev: string;                  // last remote revision seen: blob sha / Drive file version
  webUrl: string; label: string;
}

interface SessionMeta {
  id: string; title: string; createdAt: string; updatedAt: string;
  location: Location; syncStatus: SyncStatus; tags: string[];
  githubPath: string; githubSha: string;   // deprecated mirrors of location.path / location.rev
}
interface Session extends SessionMeta { sceneJSON: string }

interface Account {
  id: string; provider: "github" | "gdrive";
  login: string; displayName: string; avatarUrl: string; createdAt: string;
  status: "ok" | "needs_auth" | "invalid" | "locked";
}

interface SyncResult  { meta: SessionMeta; conflict: ConflictInfo | null; commitUrl: string }
interface ConflictInfo { remoteRev: string; remoteModifiedAt: string; remoteWebUrl: string }
interface RemoteEntry  { name: string; location: Location; size: number; modifiedAt: string; linkedSessionId: string }
```

## Sessions

| Method | Returns | Notes |
|---|---|---|
| `version()` | `string` | Release tag, or `dev` for local builds |
| `listSessions()` | `SessionMeta[]` | |
| `createSession(title)` | `Session` | Location `browser`, status `local` |
| `loadSession(id)` | `Session` | |
| `saveSession(id, sceneJSON)` | `SessionMeta` | Rejects anything that is not an Excalidraw scene. `synced` becomes `modified`, and `conflict` stays `conflict` |
| `renameSession(id, title)` | `SessionMeta` | Never moves the remote file |
| `deleteSession(id)` | `null` | Never deletes the remote file |
| `setSessionTags(id, tagsJSON)` | `SessionMeta` | 1–32 characters per tag, at most 20, deduplicated ignoring case |
| `listTags()` | `{ tag, count }[]` | |

## Accounts

| Method | Returns | Notes |
|---|---|---|
| `listAccounts()` | `Account[]` | |
| `connectGithub(token)` | `Account` | Validates the token with `GET /user`. Connecting the same login again replaces its token |
| `setGoogleToken(accessToken, expiresInSec, expectedEmail?)` | `Account` | Takes a Google Identity Services token. The token stays **in memory only**. When reconnecting, pass `expectedEmail`: a token for a different account is rejected before anything is stored |
| `disconnectAccount(id)` | `null` | Sessions keep their location. Syncing them then returns `auth_required` |

## GitHub pickers

| Method | Returns |
|---|---|
| `listRepos(accountId)` | `RepoOption[]`: repos the token can access, most recently pushed first |
| `listBranches(accountId, owner, repo)` | `string[]`: default branch first |
| `listFolders(accountId, owner, repo, branch)` | `FolderOption[]`: folders that contain drawings first |
| `checkGithubLocation(accountId, owner, repo, branch)` | `ConnectionReport`: token, repo, branch, and write checks, plus `suggestedBranch` |

## Locations and sync

| Method | Returns | Notes |
|---|---|---|
| `setLocation(sessionId, locationJSON)` | `SessionMeta` | Takes a partial location, see below. Status becomes `local` and nothing is written yet |
| `syncSession(sessionId, "push" \| "pull")` | `SyncResult` | Push writes only if the remote is still at `location.rev`. Otherwise it returns `conflict` and writes nothing. Pull replaces the local scene and its tags |
| `resolveConflict(sessionId, choice)` | `Session` | `keepMine` overwrites the remote, `takeTheirs` pulls, and `saveCopy` keeps your version as a new browser session (which it returns) and then pulls |
| `createDriveFolder(accountId, name, parentFolderId)` | `{ id, name }` | Creates a Drive folder in `parentFolderId` (`"root"` or `""` = My Drive). drawchi can always save into folders it created |
| `listRemote(folderLocationJSON)` | `RemoteEntry[]` | `.excalidraw` files in a folder, each linked to a local session if one exists |
| `importRemote(fileLocationJSON, replace?)` | `Session` | Creates a session from a file, or updates the session already linked to it. If that session is `modified` or `conflict`, nothing changes (`invalid_input`) unless `replace` is `true` |
| `getSettings()` / `setSettings(json)` | `Settings` | `setSettings` is a **partial** update: only the keys you send change, and `"defaultLocation": null` clears it. Unknown keys are rejected |

Partial locations accepted by `setLocation`:

```jsonc
{ "provider": "github", "accountId": "…", "owner": "acme", "repo": "design", "branch": "", "path": "diagrams/" } // folder/ → slug(title).excalidraw
{ "provider": "gdrive", "accountId": "…", "folderId": "1AbC…", "folderName": "Diagrams" }                       // name defaults to slug(title).excalidraw
{ "provider": "gdrive", "accountId": "…", "fileId": "1XyZ…" }                                                   // link an existing Drive file
{ "provider": "browser" }
```

An empty GitHub `branch` means the default branch. It is resolved on the first sync and
stored.

## History, previews, backup, search, library

| Method | Returns | Notes |
|---|---|---|
| `listHistory(id)` / `loadRevision(id, rev)` / `restoreRevision(id, rev)` | `Revision[]` / `RevisionContent` / `Session` | Restoring changes only the local copy (it becomes `modified`) |
| `writePreview(id, "svg" \| "png", base64)` | `{ webUrl }` | Writes `<name>.svg` or `.png` next to the remote file. Not allowed for encrypted locations |
| `previewBackup(json, mode)` / `importBackupReviewed(json, mode, token)` | `BackupPreview` / `ImportSummary` | Read-only validation and counts; reviewed import rejects changed input, mode, or session index before mutation. |
| `exportBackup(includeAccounts)` / `importBackup(json, "merge" \| "replace")` | `Backup` / `ImportSummary` | The UI zips the backup with one `.excalidraw` per session |
| `searchSessions(query)` | `SearchHit[]` | Titles, tags, and canvas text, ignoring case and accents. At most 50 hits |
| `setThumbnail(id, svg)` / `getThumbnails(idsJSON)` | `null` / `Record<id, svg>` | Cached SVGs, dropped whenever the scene changes |
| `getLibrary()` / `saveLibrary(json)` | `string` / `null` | One Excalidraw shape library for the whole workspace |

## Vault (encryption)

| Method | Returns | Notes |
|---|---|---|
| `getVaultStatus()` | `VaultStatus` | `{ enabled, unlocked }` |
| `enableVault(passphrase)` | `VaultStatus` | At least 10 characters. Encrypts stored tokens |
| `unlockVault(passphrase)` / `lockVault()` | `VaultStatus` | Unlock takes about 1 s (key derivation). A wrong passphrase returns `bad_passphrase` |
| `disableVault(passphrase)` | `VaultStatus` | Refused while any session has an encrypted location |

While the vault is locked, GitHub accounts report `status: "locked"`, and calls that need them
or that touch encrypted files return `code: "locked"`. `setLocation` accepts
`encrypted: true` for GitHub and Drive, which saves the file as `<name>.excalidraw.enc`.

## Example

```js
const api = window.drawchi;
const acct = (await api.connectGithub(token)).data;
const s = (await api.createSession("System overview")).data;
await api.setLocation(s.id, JSON.stringify({ provider: "github", accountId: acct.id, owner: "acme", repo: "design", branch: "", path: "diagrams/" }));
const r = await api.syncSession(s.id, "push");
if (r.ok && r.data.conflict) await api.resolveConflict(s.id, "saveCopy");
console.log(r.data?.commitUrl);
```

## Adding a method

1. Add it to `DrawchiAPI` in `web/src/types/drawchi.d.ts`.
2. Implement the logic in `internal/` with host tests. Storage backends implement
   `provider.Provider` in [`internal/provider`](../internal/provider/provider.go).
3. Register the method in `cmd/wasm/main.go`.
4. Document it here.
