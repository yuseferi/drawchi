// Contract between the Go Wasm engine (cmd/wasm) and the React frontend.
// Every method returns a Promise resolving to a Result envelope; it never rejects
// for domain errors (only for catastrophic bridge failures).

export type SyncStatus = "local" | "synced" | "modified";

export interface SessionMeta {
  id: string;
  title: string;
  createdAt: string; // RFC3339
  updatedAt: string; // RFC3339
  githubPath: string; // "" when never pushed/pulled, e.g. "diagrams/my-diagram.excalidraw"
  githubSha: string; // last known blob sha, "" if none
  syncStatus: SyncStatus;
  tags: string[]; // normalized: trimmed, internal whitespace collapsed, deduped case-insensitively (first spelling wins), each 1-32 chars, max 20, sorted alphabetically (case-insensitive); [] when none
}

export interface Session extends SessionMeta {
  sceneJSON: string; // full .excalidraw JSON document (type "excalidraw", version 2)
}

export interface GithubConfig {
  token: string; // whitespace is trimmed by the engine
  owner: string; // the engine also accepts "owner/repo" or a github.com URL here (repo left empty)
  repo: string;
  branch: string; // "" = the repository's default branch (resolved via GET /repos/{o}/{r})
  directory: string; // default "diagrams", no leading/trailing slash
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
  login: string; // token owner's login, "" if the token was rejected
  repoFullName: string; // "owner/repo" as GitHub reports it, "" if not reachable
  private: boolean;
  defaultBranch: string; // "" if the repo was not reachable
  branch: string; // the branch that was checked (after resolving "")
  emptyRepo: boolean; // repo has no commits yet; the first push creates the branch
  checks: ConnectionCheck[]; // always in order token, repo, branch, write
  suggestedConfig: GithubConfig | null; // normalized config with fixes applied (e.g. branch -> defaultBranch), null if nothing to suggest
}

export interface RemoteFile {
  name: string;
  path: string;
  sha: string;
  size: number;
  htmlUrl: string;
}

export interface PushResult {
  sha: string;
  commitUrl: string;
}

export interface RepoOption {
  fullName: string; // "owner/repo"
  owner: string;
  name: string;
  private: boolean;
  defaultBranch: string;
  canPush: boolean; // repo.permissions.push as reported for this token (best effort)
  pushedAt: string; // RFC3339, for sorting by recent activity
}

export interface FolderOption {
  path: string; // "" = repository root, otherwise "docs/diagrams" (no slashes at ends)
  excalidrawCount: number; // .excalidraw files directly inside it
}

export interface Result<T> {
  ok: boolean;
  data: T | null;
  error: string;
}

export interface DrawvaultAPI {
  version(): Promise<Result<string>>;

  listSessions(): Promise<Result<SessionMeta[]>>;
  createSession(title: string): Promise<Result<Session>>;
  loadSession(id: string): Promise<Result<Session>>;
  saveSession(id: string, sceneJSON: string): Promise<Result<SessionMeta>>;
  renameSession(id: string, newTitle: string): Promise<Result<SessionMeta>>;
  deleteSession(id: string): Promise<Result<null>>;
  // tagsJSON is a JSON array of strings; replaces the session's tags. Does not change syncStatus
  // unless the session is synced, in which case it becomes "modified" (tags travel with the pushed file).
  setSessionTags(id: string, tagsJSON: string): Promise<Result<SessionMeta>>;
  listTags(): Promise<Result<{ tag: string; count: number }[]>>; // all tags in use, sorted by count desc then name

  getGithubConfig(): Promise<Result<GithubConfig | null>>;
  setGithubConfig(configJSON: string): Promise<Result<null>>;
  // ok=true whenever the diagnosis ran; inspect data.ok / data.checks for the outcome.
  testConnection(configJSON: string): Promise<Result<ConnectionReport>>;
  listRemoteFiles(configJSON: string): Promise<Result<RemoteFile[]>>;

  // Autocomplete helpers for the settings form. Each needs only a valid token
  // (plus owner/repo for branches and folders); results are cached in memory briefly.
  listRepos(token: string): Promise<Result<RepoOption[]>>; // repos the token can access, most recently pushed first, max ~300
  listBranches(configJSON: string): Promise<Result<string[]>>; // default branch first, then alphabetical; [] for an empty repo
  listFolders(configJSON: string): Promise<Result<FolderOption[]>>; // all directories on the branch (git tree, recursive), folders containing .excalidraw first; [] for an empty repo
  pullFromGitHub(configJSON: string, remotePath: string): Promise<Result<Session>>;
  pushToGitHub(configJSON: string, sessionId: string): Promise<Result<PushResult>>;
}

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
