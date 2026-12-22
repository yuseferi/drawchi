# Changelog

All notable changes to drawchi are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/). Versions are released automatically from
Conventional Commit messages. Each release's notes are on the
[Releases page](https://github.com/yuseferi/drawchi/releases).

## Unreleased

### Changed

- **Google Drive access.** Request only `drive.file` (drawings and folders drawchi creates or you pick) instead of full Drive access, and choose any folder with Google Picker. This removes the unverified-app warning once the OAuth consent screen is published; existing connections must be re-approved.

### Fixed

- **Drive import.** Show My Drive as well as shared drives in Google Picker when importing drawings.

- **Google Drive sync.** Avoid repeated conflicts when only Drive metadata changes and the drawing revision stays the same.

- **Backup restore.** Validate backups and review additions, replacements, skips, and deletions before restoring.

- **Save to.** Keep the original drawing as the save target and cancel if it is deleted in another tab.

- **Storage accounts.** Show reconnect only when an account needs attention.

- **Dropdown controls.** Align select and storage-location indicators with consistent spacing.
- **Sync after.** Show the delay setting only when automatic sync is enabled.

- **Canvas deletion.** Keep the editor stable when deleting shapes in the development build.

- **Save to wizard.** Use “Save” for the final action.

- **Encryption setup.** Make the unavailable encryption option clear and provide a prominent setup action.

- **Google Drive reconnect.** Place the reconnect action alongside its message in the save wizard.

- **Google Drive save flow.** Choose encryption and save directly from the file name step.

- **Save file names.** Add the `.excalidraw` extension automatically when saving.
- **Drive folder explorer.** Use compact folder labels and create folders inline from the location bar.
- **Save to wizard.** Remove the divider above the navigation buttons on every step.

- **Google Drive folders.** Browse My Drive and shared drives, create folders, and move folders to trash from the folder explorer. Google Drive now requests full Drive access.

- **Save to Google Drive.** Reconnect or disconnect a saved account from the account step. The folder
  folder explorer opens at the top level of My Drive and supports Shared drives.
- **My Drive top level.** The folder step makes the top-level save location explicit and offers a way
  to return to it after choosing another folder.
- **Mobile workspace controls.** Keep Save and Sync visible on narrow screens, with secondary actions in one menu.
- **A location change can no longer race an in-flight sync.** Syncs, location changes, imports, and
  backups are serialized in the engine, and the location menu is disabled while a save is running.
- **Background auto-sync backs off after failures** instead of retrying on a fixed short interval.
- **Google sign-in and Picker are more robust.** Retries reuse loaded scripts, and the picker always
  settles once.
- **The Wasm bridge always resolves**, even if a result cannot be encoded.
- **Deleting a session is index-first**, so a storage failure can't leave a half-deleted drawing.
- **Account merges converge after a storage failure** instead of leaving ambiguous references.
- **CLI pull reads every file before writing**, so a failed read can't leave a half-updated folder.
- **The engine error screen retries in place** instead of reloading the page.
- **Bounded lists say so.** Repository, branch, and Drive library lists note when they hit their display cap.
- **Search no longer panics on an empty query.** Found by the new fuzz tests.

### Changed

- **Canvas connections.** Restore Excalidraw's default shape and arrow interactions by removing quick-connect handles, their shortcuts, and automatic edge centering.
- **Smaller, faster-loading engine.** The Wasm build now uses browser `fetch` instead of
  Go's `net/http`, cutting the download from about 12 MB to 5.8 MB (3.4 MB to 1.7 MB
  gzipped).
- **Go 1.27.4** builds the engine and CLI.
- **Excalidraw and lucide-react are pinned to exact versions** for reproducible builds.

### Added

- **Drawing save status.** See whether your latest edits are saved on this device or synced to GitHub or Google Drive, and retry a failed save from the workspace header.
- **Temporary live rooms.** Hosts can enable an optional encrypted relay for real-time editing, then apply the result or save it as a separate drawing.

- **Read-only board links.** Copy a link that opens a read-only snapshot of any drawing,
  including browser-only ones. The scene is compressed into the URL fragment, and viewers
  can save a copy to edit.
- **Revision comparison.** Compare a saved GitHub or Drive revision with your current drawing before restoring it.
- **Shared drives in Google Drive.** Pick folders and files from shared drives; sync,
  history, previews, and folder creation work there too.
- **Google Drive in the CLI.** `drawchi --provider gdrive --folder <id>` syncs with Drive
  using OAuth device sign-in or a short-lived access token.
- **Encrypted drawings in the CLI.** Pull/decrypt and push/encrypt `.excalidraw.enc` files
  with `--passphrase` / `DRAWCHI_PASSPHRASE`; `--encrypt` marks new uploads.
- **Fuzz tests** for scene, library, backup, and diagram parsers. Run `make fuzz`.
- **GitHub walkthrough.** Follow an illustrated guide to save an editable drawing alongside your code.
- **Try a sample drawing.** Start with a blank canvas or open an editable sample that saves in your browser.
- **Pinned drawings.** Keep frequently used drawings at the top of the sidebar and command palette on this device.
- **Drawing templates.** Save a drawing as a template on this device and start editable copies from it.
- **Share drawings.** Copy a link or export a file from the new Share menu, and see a drawchi preview when sharing the app.
- **Support drawchi.** Find the GitHub Sponsors link in the sidebar and README.
- **Create a Google Drive folder from the Save to… wizard.** Type a name and click **Create
  folder**, in My Drive or inside the folder you picked. Useful when your Drive has no folder
  for drawings yet. You can also switch back to **My Drive** with one click.

## v0.9.1

### Changed

- **drawchi now lives at https://drawchi.app/.** The old https://yuseferi.github.io/drawchi/
  address redirects there. The app is built for the root path. Browser storage belongs to the
  new address, so drawings kept only in the browser at the old address don't carry over; use
  **Back up everything** there first and restore the backup on drawchi.app.

## v0.9.0

### Changed

- **drawvault is now drawchi.** The app moved to https://yuseferi.github.io/drawchi/;
  the old https://yuseferi.github.io/drawvault/ URL no longer serves the app. Browser data
  remains available on the same origin. `window.drawvault` remains as a deprecated alias
  for one release; `window.goexcali` has been removed. The CLI accepts `DRAWVAULT_TOKEN`
  as a fallback and migrates `.drawvault/state.json` to `.drawchi/state.json` on first write.

## v0.8.1

### Fixed

- **Drawing was blocked after choosing a tool** (in development builds since v0.8.0, never
  released). Excalidraw's colour and style popovers were mistaken for app dialogs, which made
  the canvas inert. The canvas also gets focus when a drawing opens, so the first stroke made
  with a keyboard shortcut is saved.
- **Settings:** changing one setting no longer resets the others. Updates are now partial and
  atomic.
- **No more silent data loss:**
  - Edits made just before closing or reloading are saved, and you're warned while a save is
    pending.
  - **Pull latest**, **Restore**, and importing a linked file ask before replacing unsynced
    work, and offer to keep a copy.
  - A pull that finishes after you edited or moved the drawing changes nothing.
  - An older failed save can't overwrite a newer one, and failed saves retry with backoff.
  - Auto-sync no longer strands edits when you switch drawings, and it retries failed first
    pushes.
- **Restore from backup:**
  - Replace mode is all-or-nothing, so a damaged backup can't wipe your drawings.
  - Imported drawings are validated: ids, scene shape, a 64 MB limit, and unknown locations.
  - A backup can't replace a working GitHub token.
- **Accounts:**
  - A late failure from an old GitHub token no longer disconnects a token you just
    reconnected.
  - A rejected Google token now offers **Reconnect**.
  - Signing in with the wrong Google account is refused before anything is saved.
  - Google sign-in no longer risks being blocked as a popup.
- **Encryption:** turning it on or off can't leave tokens stored in plain text if the tab
  closes midway. The next unlock repairs it.
- **Storage:** a full browser storage now reports an error and undoes partial writes,
  instead of failing half-way.
- **Google Drive:** a read can't pair a file with the wrong version, rate limits (HTTP 429)
  are recognised, the Drive picker no longer hangs on errors, and `.excalidraw.enc` files
  can be picked.
- **History:** **Current** now marks only the version you actually have.
- **Keyboard and screen readers:**
  - Dialogs keep focus, including one opened on top of another, and return it to whatever
    opened them.
  - ⌘K / Ctrl+K works while the canvas has focus.
  - Enter in the command palette runs the focused command.
- **Mobile:** the sidebar opens as a drawer above the canvas.
- **Conflict dialog:** it names the drawing, even when that drawing isn't the one open.
- **Offline:** the drawing fonts are cached for offline use.
- **Releases:** a failed release resumes on the next run. Release builds are optimized like
  CI. Manual Pages deploys accept only released tags.

### Added

- A warning when drawvault is open in more than one tab. The session list now stays in sync
  across tabs.


## v0.8.0

### Added

- **MCP server for AI agents:** `drawvault mcp` lets Claude, Codex, OpenCode, Pi, and other
  MCP clients list, read (as a summary or Mermaid), search, create, and edit Excalidraw
  diagrams, in a local folder or a GitHub repo with conflict-safe commits.
  - New diagrams come from a simple nodes, edges, and groups spec with automatic layout.
  - Edits keep hand-drawn content intact.
  - `--read-only` mode and a loopback-only `--http` transport.
- `llms.txt` on the website and `AGENTS.md` in the repo, for AI agents.

## v0.7.0

### Added

- **Back up and restore:** one `.zip` with every drawing (`backup.json` plus one
  `.excalidraw` per drawing), with merge or replace on restore. drawvault asks the browser for
  persistent storage, and reminds you to back up browser-only drawings.
- **Find faster:** sidebar thumbnails, a ⌘K / Ctrl+K command palette, and search inside
  drawings (titles, tags, and canvas text, ignoring accents).
- **Encryption (optional):** a passphrase vault encrypts stored GitHub tokens, and drawings
  can be end-to-end encrypted (AES-256-GCM, PBKDF2-SHA256) and saved as `.excalidraw.enc`.
- **`drawvault` CLI** for GitHub: `ls`, `pull`, `push`, `status`, `history`, `restore`,
  `check`, with conflict-safe pushes (exit code 3) and `--json`. Binaries are attached to every
  release.
- A loading progress bar for the engine. The engine is preloaded and optimized with
  `wasm-opt`.

### Fixed

- **Shape libraries:** "Add to Excalidraw" on libraries.excalidraw.com now adds the library,
  and library items persist across reloads and drawings.

## v0.6.2

### Fixed

- A drawing linked to a disconnected or removed account no longer offers Sync and fails
  with "storage account is no longer connected". It shows **Reconnect** or **Fix storage…**
  (reconnect, choose another location, or keep it in this browser). Auto-sync skips it.
- Browser-only drawings show only **Save to…**: no Sync, Pull, or History.

## v0.6.1

### Fixed

- Back online with auto-sync on, every modified remote drawing syncs, not just the open
  one.
- History shows real times ("2 min ago · 14:32") and short commit IDs.

### Added

- Browser end-to-end tests (Playwright) against mocked GitHub and Google Drive, run in CI
  (`make e2e`).

## v0.6.0

### Added

- **Version history:** a History drawer shows earlier versions of a remote drawing, from
  GitHub commits or Google Drive revisions. You can preview any version and restore it.
- **Works offline and installs as an app:** the whole app, including the Wasm engine and
  fonts, is cached by a service worker. You can draw offline, saves to GitHub or Drive resume
  when you're back online, and browsers can install drawvault as an app.
- **Auto-sync:** optionally save remote drawings automatically 15 s to 5 min after you stop
  editing. It pauses while offline or in conflict.
- **Export:** PNG, SVG, and copy-to-clipboard, optionally with a dark background.
- **Preview images:** optionally write an `.svg` or `.png` next to each remote drawing on
  every save, so diagrams show up in GitHub READMEs and Drive.
- **Dark mode:** System, Light, or Dark, applied to both the app and the canvas.

### Fixed

- Production dependency audit: pinned patched `lodash-es` and `nanoid` releases.

## v0.5.3

### Added

- About, Privacy Policy, and Terms pages (`about.html`, `privacy.html`, `terms.html`), linked
  from the sidebar footer. Google's OAuth verification needs pages it can read.

### Fixed

- A GitHub account migrated from v0.4 with a rejected token no longer shows
  "account unavailable: auth_required" on every load. The Library shows an inline
  **Reconnect** instead, and connecting a working token takes over the old account.
- Errors from background loading no longer appear as pop-ups.
- Error messages say which account needs attention and what to do.
- A session whose saved scene is missing opens as an empty canvas instead of failing.

## v0.5.1

### Changed

- New app icon: Excalidraw's diamond tool inside a vault ring, redrawn to stay clear at
  16 px. Adds a favicon, an Apple touch icon, and a maskable icon.

## v0.5.0

### Added

- **Choose where each drawing is saved:** this browser, a GitHub repository, or Google Drive.
  A **Save to…** wizard walks you through it with pickers instead of text fields. The header
  shows a location chip for the active session.
- **Google Drive:** sign in with Google (popup, `drive.file` scope), pick a folder with
  Google's own picker, sync, and import existing `.excalidraw` files. The access token stays
  in memory only.
- **Guided GitHub connection:** a pre-filled fine-grained token link and an optional
  "create a repo" link. After that, you pick repo, branch, and folder from lists. Several
  accounts can be connected.
- **Conflict detection:** saving never overwrites a newer remote version. You choose
  **Keep mine**, **Use theirs**, or **Keep both**. The first save to an existing file is
  checked the same way.
- **Library** in the sidebar: remote drawings grouped by connected folder, imported with one
  click.
- **Storage settings:** connected accounts, their status, and reconnect or disconnect.
- GitHub files over 1 MB can now be pulled (through the Git Blobs API).

### Changed

- Bridge API: per-session `location`, accounts, `syncSession`, `resolveConflict`, and
  `listRemote`/`importRemote` replace the single GitHub config and the
  `pushToGitHub`/`pullFromGitHub` methods. Existing data is migrated automatically.
  `Result` gains a `code` field.

### Fixed

- The browser's HTTP cache could serve a stale GitHub sha and make saves fail. GitHub reads
  now bypass the cache.

## v0.4.0

### Changed

- Renamed to drawvault. Sessions saved in the browser are kept. The old URL
  https://yuseferi.github.io/goexcali/ no longer serves the app.
- The bridge is now `window.drawvault`; `window.goexcali` remains as a deprecated alias for one release.

## v0.3.0

### Added

- Tags: add several tags to each session, filter the sidebar by tag (filters combine) or
  search by title. Tags are saved in the pushed `.excalidraw` file, so they survive a pull.
- Rename the active session by clicking its title in the header.

### Changed

- New violet theme that matches Excalidraw's own colors, with text contrast raised to
  WCAG AA.

## v0.2.0

### Added

- GitHub settings accept `owner/repo` or a pasted repository URL. The branch defaults to the
  repository's default branch instead of always `main`.
- Repository, Branch, and Folder in GitHub settings autocomplete from the repos, branches,
  and folders the token can access.
- Test Connection checks the token, repository, branch, and write access separately and
  suggests a fix for each failure, such as switching to the default branch.
- GitHub errors now explain what to change, for example adding the repo to a fine-grained
  token, instead of showing only GitHub's raw message.

## v0.1.0

### Added

- Multi-session Excalidraw workspace: create, rename, delete, and switch sessions. Edits
  autosave 800 ms after you stop drawing and persist across reloads.
- Go WebAssembly engine behind a Promise-based `window.goexcali` bridge. It handles all state,
  scene validation, and storage: the session index in `localStorage`, scenes in IndexedDB.
- GitHub sync with a fine-grained token: test connection, list `.excalidraw` files in a
  folder, pull a file into a session, and push a session as a commit. Sync badges show
  Local only, Synced, or Modified.
- Export the active session as an `.excalidraw` file.
- CI, Conventional Commit PR titles, automatic semantic releases with GoReleaser, and GitHub
  Pages deployment.
- Documentation: architecture, bridge API, GitHub sync, deployment, and privacy.
