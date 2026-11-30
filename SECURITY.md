# Security policy

drawvault runs entirely in the browser. It stores a GitHub personal access token in
`localStorage` and sends it only to `api.github.com`. There is no drawvault server.

## Supported versions

Only the latest release, and the copy deployed at <https://yuseferi.github.io/drawvault/>,
receive fixes.

## Report a vulnerability

Open a [private security advisory](https://github.com/yuseferi/drawvault/security/advisories/new).
Don't use a public issue. Include the affected version or commit, the impact, and a
minimal reproduction. Never include a real token, even a revoked one.

You can expect an acknowledgement within a few days.

## What counts as a security issue

- The token, or any other stored data, being sent anywhere other than `api.github.com`.
- Script injection (XSS) through a session title, a remote file name, a scene, or any other
  content pulled from a repository.
- A crafted `.excalidraw` file that makes drawvault write to a path or repository other than
  the one configured.
- Build or release pipeline issues that could ship modified `drawvault.wasm` or web assets.

Storing the token unencrypted in `localStorage` is a documented design trade-off (see
[docs/privacy.md](docs/privacy.md)), not a vulnerability. Proposals to improve it are welcome
as regular issues.
