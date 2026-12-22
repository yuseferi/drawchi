# Privacy

drawchi's workspace is served as static files. There are no drawchi accounts, analytics, or telemetry. This page lists
everything it stores and every network request it makes.

## Stored in your browser

All data is scoped to the origin you load drawchi from, for example
`https://yuseferi.github.io`. Another origin, or a local `make dev` server, has separate
storage. The keys keep the project's original `goexcali_` prefix, so data survived the
rename.

| Data | Storage | Key |
|---|---|---|
| Session titles, timestamps, tags, location, sync status | `localStorage` | `goexcali_sessions_index` |
| Scene JSON, including embedded images | IndexedDB `goexcali` / `scenes` | `goexcali_session_<id>` |
| Connected accounts. For GitHub this includes **your token**, in plain text | `localStorage` | `goexcali_accounts` |
| Default location for new sessions | `localStorage` | `goexcali_settings` |
| Last opened session, tag filter, theme, last backup time | `localStorage` | `goexcali_active_session`, `goexcali_tag_filter`, `goexcali_theme`, `goexcali_last_backup` |
| Shape library, sidebar thumbnails | IndexedDB `goexcali` / `scenes` | `goexcali_library`, `goexcali_thumb_<id>` |
| Encryption verifier (salt plus an encrypted check value, never the passphrase) | `localStorage` | `goexcali_vault` |
| Live-room display name | `localStorage` | `goexcali_live_name` |

**Google access tokens are never stored.** They stay in memory for about an hour and are
gone when you close or reload the tab. Only the Google account's email, name, and photo URL
are saved, so the account can be listed.

Clearing site data for the origin removes all of it.

## Encryption (optional)

With **Encryption** turned on in Storage settings:

- Your passphrase is never stored. A key is derived from it (PBKDF2-SHA256, 600,000
  iterations) and kept in memory until you lock drawchi or reload the page.
- Stored GitHub tokens are encrypted at rest (AES-256-GCM).
- Drawings you mark **Encrypt this drawing** are encrypted in the browser before upload and
  saved as `.excalidraw.enc`. Each file has its own salt. GitHub and Google see only
  ciphertext: no previews, diffs, or readable content.
- There is no recovery. A forgotten passphrase makes encrypted files unreadable.

## Read-only share links

A read-only link contains the drawing itself, compressed into the URL fragment (the part
after `#`). Fragments are never sent to the host serving drawchi, so the snapshot is not
uploaded anywhere. Anyone who has the link can decode and view it, and can save a copy into
their own browser. Treat a link as sensitive when the drawing is.

## Backups

**Back up everything** downloads a `.zip` to your computer: your drawings, tags, locations,
settings, and shape library. GitHub tokens are included **only** if you tick the option,
and then in plain text, so store that file carefully. Nothing is uploaded anywhere.

> [!WARNING]
> Unless encryption is on, GitHub tokens are stored unencrypted. Anyone with access to your browser profile, and any
> script running on the same origin, can read them. Use a fine-grained token limited to the
> repositories you draw in, with only **Contents** permission, give it an expiry, and don't
> connect it on shared computers. If you deploy your own copy, don't host other untrusted
> pages on the same origin.

## Network requests

| To | When | What is sent |
|---|---|---|
| The host serving drawchi | Page load | Ordinary requests for static files (HTML, JS, CSS, `drawchi.wasm`, fonts) |
| `api.github.com` | Connecting, the pickers, the connection check, sync, Library | Your token in the `Authorization` header; scene content on save. The connection check also uploads one tiny unreferenced blob to test write access |
| `accounts.google.com`, `apis.google.com` | Only after you choose **Google Drive** | Google's sign-in and Picker scripts load from Google, and the sign-in popup is Google's page |
| `www.googleapis.com` | Drive sync, Library, import | Your Google access token; scene content on save. The `drive.file` scope only covers drawings and folders drawchi creates or you pick in Google Picker |
| Configured collaboration relay | Only when you start or join a live room | A random room identifier, encrypted edits and cursors, and normal connection metadata. The relay does not receive the encryption key, storage credentials, or plaintext scene |

Excalidraw's own collaboration and sharing backends are not used. Anyone with a live-room
invite can read and edit while the room is open. Invites carry a key in the URL fragment;
keep them between the people you want in the room. The relay can see connection timing,
message sizes, and the room identifier, and does not store the drawing.

## Revoking access

- **GitHub:** delete the token at <https://github.com/settings/personal-access-tokens>, then
  click **Disconnect** in **Storage settings**.
- **Google:** go to <https://myaccount.google.com/connections> → drawchi → **Delete all
  connections**, then click **Disconnect** in **Storage settings**.
