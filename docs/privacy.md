# Privacy

drawvault has no server, no accounts, no analytics, and no telemetry. This page lists
everything it stores and every network request it makes.

## Stored in your browser

All data is scoped to the origin you load drawvault from, for example
`https://yuseferi.github.io`. Another origin, or a local `make dev` server, has separate
storage.

| Data | Storage | Key |
|---|---|---|
| Session titles, timestamps, GitHub path, sha, sync status | `localStorage` | `goexcali_sessions_index` |
| Scene JSON, including embedded images | IndexedDB `goexcali` / `scenes` | `goexcali_session_<id>` |
| GitHub settings, **including your token**, in plain text | `localStorage` | `goexcali_github_config` |
| Last opened session | `localStorage` | `goexcali_active_session` |

Clearing site data for the origin removes all of it.

> [!WARNING]
> The token is stored unencrypted. Anyone with access to your browser profile, and any
> script running on the same origin, can read it. Use a fine-grained token limited to one
> repository with only **Contents** permission, give it an expiry, and don't save it on
> shared computers. If you deploy your own copy, don't host other untrusted pages on the
> same origin.

## Network requests

| To | When | What is sent |
|---|---|---|
| The host serving drawvault | Page load | Ordinary requests for static files (HTML, JS, CSS, `drawvault.wasm`) |
| `api.github.com` | Test Connection, listing, pull, push | Your token in the `Authorization` header; scene content on push. Test Connection also uploads one tiny unreferenced blob to check write access |

Nothing else. Excalidraw's own collaboration and sharing backends are not used. Fonts and
assets come from the deployed bundle.

## Revoking access

Delete the token at <https://github.com/settings/personal-access-tokens>, then clear the
token field in GitHub Settings or clear site data.
