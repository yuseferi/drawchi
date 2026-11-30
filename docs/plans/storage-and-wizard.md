# Plan: storage locations and setup wizard

Status: proposed · Target: v0.5 (after the drawvault rename in v0.4)

## Goals

1. Every session has a **location**: This browser, a GitHub repo, or Google Drive.
   The user picks it with a wizard on first save, and can change it later.
2. **No hand-typed fields.** The user connects an account and then picks from lists:
   repos, branches, folders, and Drive's own folder picker. The only manual step left is
   pasting a GitHub token once, because a static site can't do GitHub OAuth (see
   *Constraints*).
3. Several accounts can be connected at once (for example two GitHub tokens and one Google
   account), and each session points at one of them.

## UX

### "Save to…" wizard

Opens on the first **Save/Push** of a local session, from the location chip in the header,
and from **Settings → Storage → Add location**.

```
Step 1  Where should this drawing live?
        [ This browser ]  [ GitHub ]  [ Google Drive ]           ← big cards, connected accounts listed under each

Step 2a GitHub  ─ not connected:
          1. "Create a token for drawvault"  → opens GitHub's form pre-filled
             (name, description, Contents: Read and write, 90-day expiry).
             Optional "Need a new repo?" → github.com/new?name=my-drawings&visibility=private
          2. Paste the token. It's checked immediately (token / repo / write checks, already built).
        ─ connected: pick account

Step 3a GitHub: Repository  → searchable list (owner/name, private lock, read-only tag)
        Branch              → list, default preselected
        Folder              → list with drawing counts, or "New folder…"
        File name           → prefilled from title slug, editable, collision warning

Step 2b Google Drive: "Continue with Google" → Google popup (scope drive.file)
Step 3b Drive folder picker (Google Picker) → file name

Step 4  Review → "Save here". This writes the first version and links the session.
```

- The header shows a **location chip**, for example `GitHub · yuseferi/my-excalidraws/diagrams` or
  `Drive · My Drive/Diagrams` or `This browser`. Clicking it offers Change location /
  Open in GitHub or Drive / Unlink.
- The sidebar's "GitHub Repository" section becomes **Library**: one collapsible group per
  connected location, listing remote drawings to import.
- **Settings → Storage** lists the connected accounts (reconnect, disconnect, see the
  checks) and the default location for new sessions.

### Wizard design rules

- One decision per step, with Back and Next, and the progress shown at the top.
- Sensible defaults are preselected, so the user can usually press Next repeatedly.
- Every list has free-text fallback (paste URL or path) for power users.
- Errors appear on the step that caused them and say how to fix them, as the existing
  connection checks do.

## Engine (Go)

### Provider interface

```go
type Provider interface {
    Kind() string                                   // "github" | "gdrive"
    Check(ctx) (Report, error)                      // connection checks
    Browse(ctx, parent Location) ([]Entry, error)   // folders/files for pickers
    Read(ctx, ref FileRef) (data []byte, rev string, err error)
    Write(ctx, ref FileRef, data []byte, baseRev string, msg string) (FileRef, newRev string, err error)
}
```

- `internal/github` becomes the first implementation. Its `rev` is the blob sha, and
  `baseRev` enables **conflict detection**: if the remote sha is not the one we last saw,
  the write returns `ErrConflict` instead of overwriting. This closes the
  "last push wins" gap.
- `internal/gdrive` implements it with Drive v3 REST via `fetch`. `rev` is the file's
  `version` (or `headRevisionId`), checked before the upload. It uses multipart upload with
  mimeType `application/vnd.excalidraw+json` and a `.excalidraw` name.
- `internal/session`: `Meta` gets `location: { accountId, provider, ref, rev, webUrl }`.
  `githubPath` and `githubSha` move into it, and the index is migrated once, on load.

### Accounts

- `accounts` index in localStorage: `{ id, provider, label, login/email, createdAt }`.
  Secrets are stored per account (GitHub token; the Google token is held **in memory only**).
- Bridge additions: `listAccounts`, `connectGithub(token)`, `beginGoogleConnect()`
  (resolves after the GIS popup), `disconnectAccount(id)`, `browse(accountId, parentJSON)`,
  `setLocation(sessionId, locationJSON)`, `syncSession(sessionId)` (push/pull by provider),
  and `resolveConflict(sessionId, "keepMine" | "takeTheirs" | "saveCopy")`.
- The existing GitHub-specific methods stay for one release as wrappers, then are removed.

## Google Drive specifics

- **Auth:** Google Identity Services token client (`google.accounts.oauth2.initTokenClient`),
  which is popup-based and needs no backend. Access tokens last about 1 hour. Silent re-auth
  uses `prompt: ''`; if that fails, a "Reconnect Google" toast appears. No refresh tokens are
  stored.
- **Scope:** `https://www.googleapis.com/auth/drive.file`. The app can only see files it
  created or that the user picked in the Picker. This is the least-privilege option, it is
  not a restricted scope, and it keeps Google's verification light.
- **Folder choice:** Google Picker (`DocsView` with `setSelectFolderEnabled(true)`), which
  needs an API key and the app ID. Importing existing drawings also goes through the Picker,
  in file mode, filtered to `.excalidraw`.
- **Maintainer setup (one-time):**
  1. Create a Google Cloud project with the Drive API and Picker API enabled.
  2. On the OAuth consent screen, choose External and add the `drive.file` scope.
  3. Create an OAuth client ID (Web) with authorized origins `https://yuseferi.github.io` and
     `http://localhost:5173`.
  4. Create an API key, restricted to the Picker API and those HTTP referrers.
  5. Store the client ID, API key, and app ID as repo variables. They are inlined at build
     time with `VITE_GOOGLE_*`. These values are public by design. Forks bring their own.

## Constraints and decisions

| Decision | Choice | Why |
|---|---|---|
| GitHub auth | Guided fine-grained token (pre-filled creation URL) | GitHub OAuth needs a client secret, and its device flow is blocked by CORS in browsers. A GitHub App plus a token-exchange worker would give 1-click sign-in, but adds a server. This can be revisited later |
| Location granularity | Per session | Users mix work and personal drawings |
| Drive scope | `drive.file` | Least privilege. No broad Drive access |
| Google token storage | Memory only | Avoids storing a Google credential in localStorage. It costs a reconnect popup per browser session at most |
| Conflict handling | Compare `rev` before every write | Replaces last-push-wins on both providers |

## Milestones

1. **Provider refactor + conflict detection (GitHub only).** No UI change except the
   conflict dialog. Ship as `feat(sync)!`.
2. **Accounts + "Save to…" wizard + location chip + Library** for GitHub and This browser.
3. **Google Drive provider + GIS + Picker.** Needs the maintainer's Google Cloud setup first.
4. **Settings → Storage, default location, docs, screenshots.**

Each milestone is releasable on its own.

## Verification

- Host tests: provider contract tests run against an httptest GitHub server and an httptest
  Drive server (the same table of cases for both). Session migration tests cover old indexes.
- Browser: Playwright walks through the wizard for GitHub with a real token on a throwaway
  repo, and for Drive with a test Google account (manual for now, because Google login can't
  be automated headlessly).
- Conflict: change the remote between two pushes. The app must show the dialog and never
  overwrite silently.
