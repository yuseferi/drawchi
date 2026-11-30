# Privacy

drawvault has no server, no accounts, no analytics, and no telemetry. This page lists
everything it stores and every network request it makes.

## Stored in your browser

All data is scoped to the origin you load drawvault from, for example
`https://yuseferi.github.io`. Another origin, or a local `make dev` server, has separate
storage. The keys keep the project's original `goexcali_` prefix, so data survived the
rename.

| Data | Storage | Key |
|---|---|---|
| Session titles, timestamps, tags, location, sync status | `localStorage` | `goexcali_sessions_index` |
| Scene JSON, including embedded images | IndexedDB `goexcali` / `scenes` | `goexcali_session_<id>` |
| Connected accounts. For GitHub this includes **your token**, in plain text | `localStorage` | `goexcali_accounts` |
| Default location for new sessions | `localStorage` | `goexcali_settings` |
| Last opened session, tag filter | `localStorage` | `goexcali_active_session`, `goexcali_tag_filter` |

**Google access tokens are never stored.** They stay in memory for about an hour and are
gone when you close or reload the tab. Only the Google account's email, name, and photo URL
are saved, so the account can be listed.

Clearing site data for the origin removes all of it.

> [!WARNING]
> GitHub tokens are stored unencrypted. Anyone with access to your browser profile, and any
> script running on the same origin, can read them. Use a fine-grained token limited to the
> repositories you draw in, with only **Contents** permission, give it an expiry, and don't
> connect it on shared computers. If you deploy your own copy, don't host other untrusted
> pages on the same origin.

## Network requests

| To | When | What is sent |
|---|---|---|
| The host serving drawvault | Page load | Ordinary requests for static files (HTML, JS, CSS, `drawvault.wasm`, fonts) |
| `api.github.com` | Connecting, the pickers, the connection check, sync, Library | Your token in the `Authorization` header; scene content on save. The connection check also uploads one tiny unreferenced blob to test write access |
| `accounts.google.com`, `apis.google.com` | Only after you choose **Google Drive** | Google's sign-in and Picker scripts load from Google, and the sign-in popup is Google's page |
| `www.googleapis.com` | Drive sync, Library, import | Your Google access token; scene content on save. The `drive.file` scope limits access to files drawvault created or that you picked |

Nothing else. Excalidraw's own collaboration and sharing backends are not used.

## Revoking access

- **GitHub:** delete the token at <https://github.com/settings/personal-access-tokens>, then
  click **Disconnect** in **Storage settings**.
- **Google:** go to <https://myaccount.google.com/connections> → drawvault → **Delete all
  connections**, then click **Disconnect** in **Storage settings**.
