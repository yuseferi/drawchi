## What and why

<!-- The PR title becomes the squash commit: use a Conventional Commit, e.g. `feat(sync): warn before overwriting a newer remote`. -->

## How I tested it

## Checklist

- [ ] `make check` passes
- [ ] Bridge changes update `web/src/types/drawvault.d.ts`, `cmd/wasm/main.go`, and `docs/bridge-api.md` together
- [ ] `syscall/js` is only used in `js && wasm` build-tagged files; new logic has host tests
- [ ] No tokens, private diagrams, or personal data in code, fixtures, or screenshots
- [ ] Screenshots in `docs/assets` regenerated if the UI changed visibly
- [ ] `CHANGELOG.md` updated under **Unreleased** for user-visible changes
