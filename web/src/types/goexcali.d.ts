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
}

export interface Session extends SessionMeta {
  sceneJSON: string; // full .excalidraw JSON document (type "excalidraw", version 2)
}

export interface GithubConfig {
  token: string;
  owner: string;
  repo: string;
  branch: string; // default "main"
  directory: string; // default "diagrams", no leading/trailing slash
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

export interface Result<T> {
  ok: boolean;
  data: T | null;
  error: string;
}

export interface GoExcaliAPI {
  version(): Promise<Result<string>>;

  listSessions(): Promise<Result<SessionMeta[]>>;
  createSession(title: string): Promise<Result<Session>>;
  loadSession(id: string): Promise<Result<Session>>;
  saveSession(id: string, sceneJSON: string): Promise<Result<SessionMeta>>;
  renameSession(id: string, newTitle: string): Promise<Result<SessionMeta>>;
  deleteSession(id: string): Promise<Result<null>>;

  getGithubConfig(): Promise<Result<GithubConfig | null>>;
  setGithubConfig(configJSON: string): Promise<Result<null>>;
  testConnection(configJSON: string): Promise<Result<boolean>>;
  listRemoteFiles(configJSON: string): Promise<Result<RemoteFile[]>>;
  pullFromGitHub(configJSON: string, remotePath: string): Promise<Result<Session>>;
  pushToGitHub(configJSON: string, sessionId: string): Promise<Result<PushResult>>;
}

declare global {
  interface Window {
    goexcali?: GoExcaliAPI;
    Go: new () => {
      importObject: WebAssembly.Imports;
      run(instance: WebAssembly.Instance): Promise<void>;
    };
  }
}

export {};
