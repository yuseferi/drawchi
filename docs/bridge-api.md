# Bridge API reference

The Go engine registers `window.drawvault` once the Wasm module starts. The contract lives in
[`web/src/types/drawvault.d.ts`](../web/src/types/drawvault.d.ts). If this page and that file
disagree, the file wins.

Every method returns a `Promise<Result<T>>` that resolves and never rejects for domain errors:

```ts
interface Result<T> { ok: boolean; data: T | null; error: string }
```

String arguments are required. Passing a non-string returns
`{ ok: false, error: "argument N must be a string" }`.

## Types

```ts
type SyncStatus = "local" | "synced" | "modified";

interface SessionMeta {
  id: string;          // 32 hex chars, random
  title: string;
  createdAt: string;   // RFC 3339, UTC
  updatedAt: string;   // RFC 3339, UTC
  githubPath: string;  // "" until first push/pull, e.g. "diagrams/system-overview.excalidraw"
  githubSha: string;   // last known blob sha, "" if none
  syncStatus: SyncStatus;
  tags: string[];      // normalized, sorted; [] when none
}

interface Session extends SessionMeta { sceneJSON: string } // full .excalidraw document

interface GithubConfig { token: string; owner: string; repo: string; branch: string; directory: string }

interface RepoOption   { fullName: string; owner: string; name: string; private: boolean; defaultBranch: string; canPush: boolean; pushedAt: string }
interface FolderOption { path: string; excalidrawCount: number } // path "" = repository root

interface ConnectionCheck  { id: "token" | "repo" | "branch" | "write"; status: "pass" | "fail" | "warn" | "skip"; message: string; hint: string }
interface ConnectionReport {
  ok: boolean; login: string; repoFullName: string; private: boolean;
  defaultBranch: string; branch: string; emptyRepo: boolean;
  checks: ConnectionCheck[]; suggestedConfig: GithubConfig | null;
}
interface RemoteFile   { name: string; path: string; sha: string; size: number; htmlUrl: string }
interface PushResult   { sha: string; commitUrl: string }
```

## Engine

| Method | Returns | Notes |
|---|---|---|
| `version()` | `string` | Release tag the engine was built from (for example `v0.2.0`), or `dev` for local builds |

## Sessions

| Method | Returns | Notes |
|---|---|---|
| `listSessions()` | `SessionMeta[]` | Always an array, empty when there are no sessions |
| `createSession(title)` | `Session` | Starts with an empty scene. Status `local` |
| `loadSession(id)` | `Session` | Reads metadata from `localStorage` and the scene from IndexedDB |
| `saveSession(id, sceneJSON)` | `SessionMeta` | Rejects JSON without `"type": "excalidraw"`. Sets `modified` if the session has a `githubSha` and the content changed |
| `renameSession(id, newTitle)` | `SessionMeta` | Does not rename the remote file. `githubPath` stays as it is |
| `setSessionTags(id, tagsJSON)` | `SessionMeta` | Replaces the tags with a JSON array of strings. Tags are trimmed and deduplicated ignoring case. Each must be 1–32 characters, with at most 20. A synced session becomes `modified` |
| `listTags()` | `{ tag, count }[]` | Every tag in use, most used first |
| `deleteSession(id)` | `null` | Removes the index entry and the IndexedDB scene. Never touches GitHub |

## GitHub

Each GitHub method takes the settings as a JSON string, so pass `JSON.stringify(config)`.
The engine trims the token. `owner` may also be `owner/repo` or a github.com URL, and the engine
splits it. An empty `branch` means the repository's default branch, and an empty `directory`
means `diagrams`. Leading and trailing slashes in `directory` are trimmed.

Failed requests come back as `ok: false` with a readable message and GitHub's original
message in parentheses. For example: `repository acme/design not found or this token can't
see it … (Not Found)`.

| Method | Returns | Notes |
|---|---|---|
| `getGithubConfig()` | `GithubConfig \| null` | `null` until settings are saved |
| `setGithubConfig(configJSON)` | `null` | Normalizes the settings and saves them to `localStorage` |
| `testConnection(configJSON)` | `ConnectionReport` | Runs the token, repository, branch, and write checks. `ok: true` whenever the checks ran; look at `data.ok` and `data.checks` for the outcome. `suggestedConfig` contains a corrected config, for example with the default branch, when there is a fix |
| `listRepos(token)` | `RepoOption[]` | Repositories the token can access (`GET /user/repos`), most recently pushed first, up to about 300. Used to autocomplete the settings form |
| `listBranches(configJSON)` | `string[]` | Default branch first, then alphabetical. `[]` for an empty repository |
| `listFolders(configJSON)` | `FolderOption[]` | Every directory on the branch (recursive Git tree). Folders that contain `.excalidraw` files come first. `[]` for an empty repository |
| `listRemoteFiles(configJSON)` | `RemoteFile[]` | `*.excalidraw` files directly in `directory` on `branch`. A missing folder gives `[]` |
| `pullFromGitHub(configJSON, remotePath)` | `Session` | Creates a session, or updates the one already linked to `remotePath`. Status `synced` |
| `pushToGitHub(configJSON, sessionId)` | `PushResult` | Creates or updates the file and stores the new sha. `commitUrl` links to the commit on github.com |

## Example

```ts
const api = window.drawvault!;

const created = await api.createSession("System overview");
if (!created.ok) throw new Error(created.error);

await api.saveSession(created.data!.id, JSON.stringify({
  type: "excalidraw", version: 2, source: "my-script",
  elements: [], appState: {}, files: {},
}));

const config = JSON.stringify({ token, owner: "acme", repo: "design", branch: "main", directory: "diagrams" });
const pushed = await api.pushToGitHub(config, created.data!.id);
console.log(pushed.ok ? pushed.data!.commitUrl : pushed.error);
```

The bridge is also handy for scripting from the browser devtools console, for example to
bulk-import scenes.

## Adding a method

1. Add it to `DrawvaultAPI` in `web/src/types/drawvault.d.ts`.
2. Implement the logic in `internal/` with host tests.
3. Register it in `cmd/wasm/main.go` with `add("name", func(a []js.Value) (any, error) { ... })`.
   The `promise` helper handles the goroutine, the envelope, and panic recovery.
4. Document it here.
