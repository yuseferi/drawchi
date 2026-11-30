# Contributing to drawvault

Thanks for helping. drawvault is small on purpose: a Go engine that owns the data, a React UI
that renders it, and GitHub as the only remote. Changes that keep it that way are the
easiest to accept.

## Development setup

Requires Go 1.21+ (CI uses the version in `go.mod`) and Node.js 20+ (CI uses 22).

```sh
git clone https://github.com/yuseferi/drawvault.git
cd drawvault
npm --prefix web ci
make dev
```

`make dev` rebuilds the Wasm engine once and then runs Vite with hot reload for the React
code. After changing Go code, run `make wasm` and reload the page.

## Where things go

| Change | Location | Test with |
|---|---|---|
| Session logic, validation, sync status | `internal/session` | `go test ./internal/session` (in-memory stores) |
| GitHub API behavior | `internal/github` | `go test ./internal/github` (`httptest` server) |
| Browser storage adapters | `internal/session/storage_js.go` | `GOOS=js GOARCH=wasm go vet ./...` and a manual check in the browser |
| New bridge method | `drawvault.d.ts` → `internal/` → `cmd/wasm/main.go` → `docs/bridge-api.md` | See [docs/bridge-api.md](docs/bridge-api.md#adding-a-method) |
| UI | `web/src` | `npm --prefix web run build` and the browser |

Rules of thumb:

- **Keep `syscall/js` out of `internal/` logic.** Only `*_js.go` files with the
  `js && wasm` build tag may import it, so everything else stays testable on the host.
- **Bridge methods resolve, never reject.** Return an `error` from the Go function, and the
  `promise` helper turns it into `{ ok: false, error }`.
- **Don't change the bridge shape silently.** `web/src/types/drawvault.d.ts` is the
  contract. Update it, the Go side, and the docs in the same PR.
- **Never test against the real GitHub API**, and never commit tokens, even expired ones.
- Don't put real diagrams from private projects in fixtures or screenshots.

## Checks

```sh
make check        # gofmt check, go vet (host + js/wasm), go test, full build
go test -race ./... # CI also runs the tests with the race detector
gofmt -w cmd internal
```

CI runs the same steps on every pull request and uploads the built site as an artifact, so
reviewers can download it and try it.

### Browser tests

```sh
npm --prefix web ci
npm --prefix e2e ci
npm --prefix e2e exec -- playwright install chromium
make e2e
```

The Chromium tests build the real app and Wasm engine, but mock GitHub, Drive and Google
sign-in entirely in the browser. No credentials or external network access are needed.
For a locally installed Chrome, set `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` to its path.

### Docs graphics

The images in `docs/assets` are generated, and the workspace screenshots come from the real
app with synthetic sessions. See [docs/assets/README.md](docs/assets/README.md) for how to
regenerate them after UI changes.

## Commits and releases

Releases are automatic. Pull requests are squash-merged, so the **pull request title**
becomes the commit message on `main`. It must follow
[Conventional Commits](https://www.conventionalcommits.org/), and a check enforces it:

| Title starts with | Release |
|---|---|
| `feat:` or `feat(scope):` | minor version (`v0.1.0` → `v0.2.0`) |
| `fix:` or `perf:` | patch version (`v0.1.0` → `v0.1.1`) |
| `type!:` or a `BREAKING CHANGE:` footer | major version; minor while below 1.0 |
| `docs:`, `test:`, `ci:`, `chore:`, `refactor:`, `build:`, `revert:` | no release |

Useful scopes: `engine`, `sync`, `ui`, `bridge`, `docs`, `deps`.

After CI passes on `main`, `.github/workflows/release.yml`:

1. computes the next version with `scripts/next-version.sh` (run it locally to preview),
2. tags it and runs GoReleaser, which publishes a GitHub release with grouped notes, the web
   bundle `drawvault-web_<version>.tar.gz`, `drawvault.wasm`, `wasm_exec.js`, and `SHA256SUMS`,
3. deploys that build to GitHub Pages.

A maintainer can also run the workflow by hand with an explicit version, for example
`v1.0.0`.

Add user-visible changes to `CHANGELOG.md` under **Unreleased** in the same pull request.

Dependency updates come from Renovate on Monday mornings, with `chore(deps)` and `ci` titles,
so they don't trigger releases by themselves.

## Reporting bugs

Use the issue templates. Include the drawvault version (run `await window.drawvault.version()` in the devtools
console), your browser, and the steps. Never paste
tokens. For security problems, see [SECURITY.md](SECURITY.md).

By contributing you agree that your contributions are licensed under the [MIT License](LICENSE),
and you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).
