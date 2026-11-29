# Changelog

All notable changes to GoExcali are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/). Versions are released automatically from
Conventional Commit messages. Each release's notes are on the
[Releases page](https://github.com/yuseferi/goexcali/releases).

## Unreleased

### Changed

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
