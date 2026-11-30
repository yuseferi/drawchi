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
  status: "ok" | "needs_auth" | "invalid";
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
  sceneJSON: string; // the .excalidraw document at that revision (drawvault tag metadata stripped)
  tags: string[]; // tags stored in that revision's file metadata
}

export type ErrorCode =
  | "" // generic / unclassified
  | "auth_required" // gdrive token missing/expired or github token revoked -> reconnect account, then retry
  | "not_found" // remote file/repo/folder gone
  | "forbidden" // credentials lack permission
  | "rate_limited"
  | "network"
  | "invalid_input";

export interface Result<T> {
  ok: boolean;
  data: T | null;
  error: string;
  code: ErrorCode; // "" when ok
}

export interface DrawvaultAPI {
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
  // The UI obtains the token via Google Identity Services (scope drive.file) and hands it over.
  // First call creates the account (GET drive/v3/about for email/name/photo); later calls
  // with the same email refresh the in-memory token. expiresInSec from the GIS response.
  setGoogleToken(accessToken: string, expiresInSec: number): Promise<Result<Account>>;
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
  // pull: replace local scene with remote; tags from file metadata (drawvault.tags / legacy goexcali.tags).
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
  // Creates a session from a remote file, or updates and returns the session already linked to it.
  importRemote(fileLocationJSON: string): Promise<Result<Session>>;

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
  // "chore(diagram): preview for <title> via drawvault"; gdrive: create/update sibling file by name.
  // dataBase64 is the raw file bytes, base64-encoded. Browser sessions -> invalid_input.
  writePreview(sessionId: string, format: "svg" | "png", dataBase64: string): Promise<Result<{ webUrl: string }>>;

  // ── Settings ────────────────────────────────────────────────────────────────
  getSettings(): Promise<Result<Settings>>;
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
    drawvault?: DrawvaultAPI;
    /** Deprecated alias for one release; use drawvault. */
    goexcali?: DrawvaultAPI;
    Go: new () => {
      importObject: WebAssembly.Imports;
      run(instance: WebAssembly.Instance): Promise<void>;
    };
  }
}

export {};
