// Contract between the Go Wasm engine (cmd/wasm) and the React frontend.
// Every method returns a Promise resolving to a Result envelope; it never rejects
// for domain errors (only for catastrophic bridge failures).
//
// v0.5 ("storage locations"): sessions have a per-session Location (this browser,
// a GitHub repo path, or a Google Drive file); credentials live in Accounts.
// The v0.4 GitHub-config methods are removed; the engine migrates old data on startup
// (see "Migration" at the bottom).

export type SyncStatus =
  | "local" // never written to its remote location (or location is "browser")
  | "synced" // local scene == remote at location.rev
  | "modified" // edited locally since the last sync
  | "conflict"; // last push found a newer remote revision; resolve with resolveConflict

export type ProviderKind = "browser" | "github" | "gdrive";

export interface Location {
  provider: ProviderKind;
  accountId: string; // "" for browser
  // github: the file is owner/repo@branch:path ("" branch = repo default, resolved and stored on first sync)
  owner: string;
  repo: string;
  branch: string;
  path: string; // full file path in the repo, e.g. "diagrams/roadmap.excalidraw"
  // gdrive: the file is fileId inside folderId ("" fileId = not created yet; created on first push)
  fileId: string;
  folderId: string; // "root" allowed for My Drive root
  folderName: string; // display only
  name: string; // file name incl. ".excalidraw" (gdrive; for github derived from path)
  // common
  encrypted: boolean; // file content is end-to-end encrypted with the vault passphrase (see Vault); false for browser
  rev: string; // last remote revision seen (github blob sha, gdrive file version); "" before first sync
  webUrl: string; // link to open the file on github.com / drive.google.com ("" if unknown)
  label: string; // engine-computed display string, e.g. "yuseferi/my-excalidraws › diagrams/roadmap.excalidraw" or "My Drive › Diagrams › roadmap.excalidraw" or "This browser"
}
// For every field not relevant to the provider the engine returns "" (never undefined).

export interface SessionMeta {
  id: string;
  title: string;
  createdAt: string; // RFC3339
  updatedAt: string; // RFC3339
  location: Location; // provider "browser" for new sessions unless settings.defaultLocation says otherwise
  syncStatus: SyncStatus;
  tags: string[]; // normalized: trimmed, internal whitespace collapsed, deduped case-insensitively (first spelling wins), each 1-32 chars, max 20, sorted alphabetically (case-insensitive); [] when none
  /** @deprecated v0.5: mirrors location.path when provider is github, else "". Removed in v0.6. */
  githubPath: string;
  /** @deprecated v0.5: mirrors location.rev when provider is github, else "". Removed in v0.6. */
  githubSha: string;
}

export interface Session extends SessionMeta {
  sceneJSON: string; // full .excalidraw JSON document (type "excalidraw", version 2)
}

export interface Account {
  id: string; // stable, engine-generated
  provider: "github" | "gdrive";
  login: string; // github login or google email
  displayName: string;
  avatarUrl: string; // may be ""
  createdAt: string;
  // github: "ok" once the token validated; "invalid" if a later call got 401.
  // gdrive: access tokens live in memory only, so after a reload this is "needs_auth"
  // until the UI calls setGoogleToken again.
  status: "ok" | "needs_auth" | "invalid" | "locked"; // locked: vault enabled and not unlocked, token unavailable
}

export interface Settings {
  autoSync: boolean; // default false. When true the UI pushes remote sessions automatically after edits (UI owns the timer; engine only persists the flag)
  autoSyncDelaySec: number; // idle delay before an automatic push; default 30, clamped to 5..600
  previewFormat: "none" | "svg" | "png"; // default "none". After a successful push the UI renders a preview and calls writePreview
  defaultLocation: Location | null; // a *folder* location used to prefill the wizard. github: path = folder path ("" = repo root). gdrive: folderId/folderName set; fileId/name "".
}

export type ConnectionCheckId = "token" | "repo" | "branch" | "write";
export type ConnectionCheckStatus = "pass" | "fail" | "warn" | "skip";

export interface ConnectionCheck {
  id: ConnectionCheckId;
  status: ConnectionCheckStatus;
  message: string; // what was found, e.g. "Signed in as yuseferi"
  hint: string; // what to do about it, "" when nothing to do
}

export interface ConnectionReport {
  ok: boolean; // true when no check has status "fail"
  login: string;
  repoFullName: string;
  private: boolean;
  defaultBranch: string;
  branch: string;
  emptyRepo: boolean;
  checks: ConnectionCheck[]; // order token, repo, branch, write
  suggestedBranch: string; // e.g. the default branch when the requested one is missing; "" if none
}

export interface RepoOption {
  fullName: string;
  owner: string;
  name: string;
  private: boolean;
  defaultBranch: string;
  canPush: boolean;
  pushedAt: string;
}

export interface FolderOption {
  path: string; // "" = repository root
  excalidrawCount: number;
}

export interface RemoteEntry {
  name: string; // file name, e.g. "roadmap.excalidraw"
  location: Location; // full file location (rev = current remote revision); pass to importRemote
  size: number; // bytes, 0 if unknown
  modifiedAt: string; // RFC3339, "" if unknown
  linkedSessionId: string; // id of the local session already linked to this file, "" if none
}

export interface ConflictInfo {
  remoteRev: string;
  remoteModifiedAt: string; // "" if unknown
  remoteWebUrl: string;
}

export interface SyncResult {
  meta: SessionMeta;
  conflict: ConflictInfo | null; // non-null => nothing was written; meta.syncStatus === "conflict"
  commitUrl: string; // github push: commit html_url; otherwise ""
}

export interface Revision {
  id: string; // github: commit sha; gdrive: revision id
  createdAt: string; // RFC3339
  author: string; // github commit author name/login, gdrive lastModifyingUser.displayName; "" if unknown
  message: string; // github commit message (first line); gdrive ""
  size: number; // bytes, 0 if unknown
  webUrl: string; // github commit html_url; gdrive file webViewLink (Drive has no per-revision URL); "" if unknown
  current: boolean; // true for the revision matching location.rev
}

export interface RevisionContent {
  revision: Revision;
  sceneJSON: string; // the .excalidraw document at that revision (drawchi tag metadata stripped)
  tags: string[]; // tags stored in that revision's file metadata
}

export interface BackupSession {
  meta: SessionMeta;
  sceneJSON: string;
}

export interface Backup {
  format: "drawchi-backup";
  version: 1;
  createdAt: string; // RFC3339
  appVersion: string;
  settings: Settings;
  sessions: BackupSession[];
  // Only when exportBackup(includeAccounts=true): GitHub tokens included in plain text; Google tokens never.
  accounts: { id: string; provider: "github" | "gdrive"; login: string; displayName: string; token: string }[] | null;
  libraryJSON: string; // the shape library (same format as getLibrary), "[]" if empty
}

export interface ImportSummary {
  added: number; // new sessions created
  updated: number; // existing sessions (same id) replaced because the backup copy is newer (merge) or mode replace
  skipped: number; // existing sessions kept because they are newer than the backup copy (merge)
  deleted: number; // existing sessions removed by replace
  accounts: number; // github accounts restored (only if the backup contained accounts)
}

export interface SearchHit {
  sessionId: string;
  title: string;
  tags: string[];
  updatedAt: string;
  score: number; // higher is better; title matches rank above content matches
  matchedIn: ("title" | "tags" | "text")[];
  snippet: string; // up to ~120 chars of the best matching text-element content, "" if matched only on title/tags
}

export interface VaultStatus {
  enabled: boolean; // a passphrase protects stored GitHub tokens and can encrypt drawings
  unlocked: boolean; // key is in memory for this tab (always false after reload until unlockVault)
}

export type ErrorCode =
  | "" // generic / unclassified
  | "auth_required" // gdrive token missing/expired or github token revoked -> reconnect account, then retry
  | "not_found" // remote file/repo/folder gone
  | "forbidden" // credentials lack permission
  | "rate_limited"
  | "network"
  | "invalid_input"
  | "locked" // vault is locked: call unlockVault, then retry
  | "bad_passphrase"; // wrong passphrase (unlock, disable, or decrypting a file encrypted with another passphrase)

export interface Result<T> {
  ok: boolean;
  data: T | null;
  error: string;
  code: ErrorCode; // "" when ok
}

export interface DrawchiAPI {
  version(): Promise<Result<string>>;

  // ── Sessions (unchanged semantics) ──────────────────────────────────────────
  listSessions(): Promise<Result<SessionMeta[]>>;
  createSession(title: string): Promise<Result<Session>>; // location = browser
  loadSession(id: string): Promise<Result<Session>>;
  // A synced session becomes "modified" when content changes; a "conflict" session stays "conflict".
  saveSession(id: string, sceneJSON: string): Promise<Result<SessionMeta>>;
  renameSession(id: string, newTitle: string): Promise<Result<SessionMeta>>; // never moves the remote file
  deleteSession(id: string): Promise<Result<null>>; // never deletes the remote file
  setSessionTags(id: string, tagsJSON: string): Promise<Result<SessionMeta>>;
  listTags(): Promise<Result<{ tag: string; count: number }[]>>;

  // ── Accounts ────────────────────────────────────────────────────────────────
  listAccounts(): Promise<Result<Account[]>>;
  // Validates via GET /user; if an account with the same login exists, replaces its token and returns it.
  connectGithub(token: string): Promise<Result<Account>>;
  // The UI obtains the token via Google Identity Services (scope drive) and hands it over.
  // First call creates the account (GET drive/v3/about for email/name/photo); later calls
  // with the same email refresh the in-memory token. expiresInSec from the GIS response.
  // expectedEmail (when reconnecting a known account): a token for a different Google account is
  // rejected with invalid_input before anything is stored.
  setGoogleToken(accessToken: string, expiresInSec: number, expectedEmail?: string): Promise<Result<Account>>;
  // Removes credentials. Sessions keep their location; syncing them returns code "auth_required".
  disconnectAccount(accountId: string): Promise<Result<null>>;

  // ── GitHub pickers (by account) ─────────────────────────────────────────────
  listRepos(accountId: string): Promise<Result<RepoOption[]>>;
  listBranches(accountId: string, owner: string, repo: string): Promise<Result<string[]>>;
  listFolders(accountId: string, owner: string, repo: string, branch: string): Promise<Result<FolderOption[]>>;
  // Same checks as v0.4 (token, repo, branch, write) for a chosen repo/branch.
  checkGithubLocation(accountId: string, owner: string, repo: string, branch: string): Promise<Result<ConnectionReport>>;

  // ── Locations & sync ────────────────────────────────────────────────────────
  // Point a session at a location. locationJSON is a partial Location:
  //  github: {provider, accountId, owner, repo, branch, path}  (path may be a folder ending in "/" -> engine appends slug(title)+".excalidraw")
  //  gdrive: {provider, accountId, folderId, folderName, name?} (name defaults to slug(title)+".excalidraw"), or {provider, accountId, fileId} to link an existing file
  //  browser: {provider:"browser"}
  // Resets rev and sets syncStatus "local" (nothing is written until syncSession push).
  // If the target file already exists remotely (github path / gdrive name in folder), the engine
  // still links it; the first push will then report a conflict instead of overwriting.
  setLocation(sessionId: string, locationJSON: string): Promise<Result<SessionMeta>>;
  // push: write local scene; if remote rev != location.rev (and the file exists) -> conflict, nothing written.
  // pull: replace local scene with remote; tags from drawchi, then legacy drawvault or goexcali metadata.
  // browser location: push/pull are no-ops returning the meta.
  syncSession(sessionId: string, mode: "push" | "pull"): Promise<Result<SyncResult>>;
  //  keepMine:   overwrite remote with local (using the current remote rev)
  //  takeTheirs: replace local with remote
  //  saveCopy:   copy local scene into a new browser-location session titled "<title> (my copy)", then takeTheirs; returns the copy
  resolveConflict(sessionId: string, choice: "keepMine" | "takeTheirs" | "saveCopy"): Promise<Result<Session>>;

  // ── Library (remote files you can import) ───────────────────────────────────
  // folderLocationJSON: github {provider, accountId, owner, repo, branch, path:"folder"} or gdrive {provider, accountId, folderId}.
  // gdrive without folderId lists every .excalidraw file the app can see (drive.file scope: files it created or that were picked).
  listRemote(folderLocationJSON: string): Promise<Result<RemoteEntry[]>>;
  // Creates a folder in the user's Google Drive (inside parentFolderId, or "root" / "" for My Drive)
  // and returns it. With the drive.file scope drawchi can always save into folders it created.
  // name: 1-255 characters, trimmed; otherwise invalid_input.
  createDriveFolder(accountId: string, name: string, parentFolderId: string): Promise<Result<{ id: string; name: string }>>;
  // Creates a session from a remote file, or updates and returns the session already linked to it.
  // If the file is linked to a session that is "modified" or "conflict", nothing changes and the
  // result is invalid_input, unless replace is true. Also fails (invalid_input) if the linked
  // session was edited or moved while the remote file was being read.
  importRemote(fileLocationJSON: string, replace?: boolean): Promise<Result<Session>>;

  // ── History ─────────────────────────────────────────────────────────────────
  // Newest first, at most 50. Browser sessions and never-synced sessions -> [].
  // github: commits touching location.path on location.branch. gdrive: file revisions
  // (Drive may prune old revisions of binary files after ~30 days / 100 revisions).
  listHistory(sessionId: string): Promise<Result<Revision[]>>;
  // Read-only fetch of one revision for preview. Does not change the session.
  loadRevision(sessionId: string, revisionId: string): Promise<Result<RevisionContent>>;
  // Replace the local scene (and tags) with that revision. Remote is untouched; syncStatus becomes
  // "modified" (or stays "conflict"). The user publishes it with syncSession push like any edit.
  restoreRevision(sessionId: string, revisionId: string): Promise<Result<Session>>;

  // ── Previews ────────────────────────────────────────────────────────────────
  // Write a rendered preview next to the session's remote file: same folder, same base name,
  // extension ".svg" or ".png" (e.g. diagrams/roadmap.svg). Overwrites any existing preview
  // (previews are derived data; no conflict check). github: one commit
  // "chore(diagram): preview for <title> via drawchi"; gdrive: create/update sibling file by name.
  // dataBase64 is the raw file bytes, base64-encoded. Browser sessions -> invalid_input.
  writePreview(sessionId: string, format: "svg" | "png", dataBase64: string): Promise<Result<{ webUrl: string }>>;

  // ── Backup ──────────────────────────────────────────────────────────────────
  // Everything in this browser as one JSON document (the UI zips it together with one
  // .excalidraw file per session). Tags are included in meta; locations are included.
  exportBackup(includeAccounts: boolean): Promise<Result<Backup>>;
  // mode "merge": add sessions with unknown ids; for known ids keep whichever updatedAt is newer.
  // mode "replace": delete all local sessions first, then import all. Settings are restored in both
  // modes only if the backup's defaultLocation account exists (else defaultLocation = null).
  // Locations pointing at accounts that don't exist after import are kept as-is (UI shows "Fix storage").
  // Rejects unknown format/version with code invalid_input.
  previewBackup(backupJSON: string, mode: "merge" | "replace"): Promise<Result<ImportSummary & { token: string; empty: boolean }>>;
  importBackupReviewed(backupJSON: string, mode: "merge" | "replace", token: string): Promise<Result<ImportSummary>>;
  importBackup(backupJSON: string, mode: "merge" | "replace"): Promise<Result<ImportSummary>>;

  // ── Search & thumbnails ─────────────────────────────────────────────────────
  // Case-insensitive, diacritic-insensitive substring search over titles, tags and the text of
  // text elements (and bound text) in every session's scene. Empty query -> [] . Max 50 hits.
  searchSessions(query: string): Promise<Result<SearchHit[]>>;
  // Thumbnails are small SVG strings (<= 64 KB each) rendered by the UI and cached by the engine
  // in IndexedDB (key goexcali_thumb_<id>). A thumbnail is dropped whenever the session's scene
  // changes (saveSession with different content, pull, restoreRevision, import), so a missing entry
  // means "render a new one".
  setThumbnail(sessionId: string, svg: string): Promise<Result<null>>;
  getThumbnails(sessionIdsJSON: string): Promise<Result<Record<string, string>>>; // only ids that have a cached thumbnail

  // ── Shape library ───────────────────────────────────────────────────────────
  // One workspace-wide Excalidraw library shared by all sessions, stored in IndexedDB
  // (key goexcali_library). libraryJSON is a JSON array of Excalidraw LibraryItem objects
  // ({id, status, elements, created, name?}). getLibrary returns "[]" when empty.
  // saveLibrary validates it's a JSON array of objects with an "elements" array (else invalid_input).
  getLibrary(): Promise<Result<string>>;
  saveLibrary(libraryJSON: string): Promise<Result<null>>;

  // ── Vault (encryption) ──────────────────────────────────────────────────────
  // One passphrase per browser profile. Key derivation: PBKDF2-SHA256, 600k iterations, 16-byte
  // random salt; AES-256-GCM. The passphrase and key are never persisted; the key lives in
  // memory until lockVault or reload.
  //  * Stored GitHub tokens are encrypted at rest while the vault is enabled (Google tokens are
  //    never stored anyway). Locked => github accounts report status "locked" and calls needing
  //    them fail with code "locked".
  //  * Locations with encrypted=true store files as `<name>.excalidraw.enc`:
  //    {"type":"drawvault-encrypted","version":1,"kdf":{"name":"PBKDF2-SHA256","iterations":600000,"salt":b64},
  //     "cipher":"AES-256-GCM","iv":b64,"data":b64}  (each file has its own salt; anyone with the
  //    passphrase can open it, e.g. teammates). Tags are inside the ciphertext. Previews are never
  //    written for encrypted locations. History/restore decrypt each revision.
  // There is no recovery: a forgotten passphrase means encrypted files cannot be opened.
  getVaultStatus(): Promise<Result<VaultStatus>>;
  enableVault(passphrase: string): Promise<Result<VaultStatus>>; // min 10 chars (invalid_input); encrypts stored tokens; leaves it unlocked
  unlockVault(passphrase: string): Promise<Result<VaultStatus>>; // bad_passphrase on mismatch
  lockVault(): Promise<Result<VaultStatus>>;
  // Requires the current passphrase. Decrypts stored tokens back to plain storage. Fails with
  // invalid_input while any session has an encrypted location (move or re-save them first).
  disableVault(passphrase: string): Promise<Result<VaultStatus>>;
  // setLocation accepts encrypted:true for github/gdrive only when the vault is unlocked (else "locked").
  // importRemote/listRemote recognise `.excalidraw.enc` files; reading them needs the vault unlocked.

  // ── Settings ────────────────────────────────────────────────────────────────
  getSettings(): Promise<Result<Settings>>;
  // Partial update: only keys present in settingsJSON change; others keep their stored values.
  // "defaultLocation": null clears it. Unknown keys -> invalid_input. Returns the full merged settings.
  setSettings(settingsJSON: string): Promise<Result<Settings>>;
}

// Migration (engine, once on startup, idempotent):
//  * goexcali_github_config {token, owner, repo, branch, directory} -> a github Account (token kept)
//    + settings.defaultLocation = {github, owner, repo, branch, path: directory}; old key removed.
//  * sessions with githubPath -> location {github, accountId: that account, owner, repo, branch, path: githubPath, rev: githubSha};
//    if no config existed, location stays github with accountId "" (syncing returns auth_required).
//  * every other session -> location browser.

declare global {
  interface Window {
    drawchi?: DrawchiAPI;
    /** Deprecated alias for one release; use drawchi. */
    drawvault?: DrawchiAPI;
    Go: new () => {
      importObject: WebAssembly.Imports;
      run(instance: WebAssembly.Instance): Promise<void>;
    };
  }
}

export {};
