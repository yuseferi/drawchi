# Google Drive

drawchi can save each drawing as an `.excalidraw` file in your Google Drive. Everything
runs in your browser: drawchi has no server, so Google sends your Drive data only to this
page.

## Save a drawing to Drive

1. Click **Save to…** (or the location chip in the header) and choose **Google Drive**.
2. Click **Continue with Google**, pick your account, and allow access. drawchi asks for
   full Google Drive access (`drive`) so the folder explorer can browse, create, and move folders to trash in My Drive and shared drives.
3. Select the current folder to open the folder explorer. Browse My Drive or shared drives, create folders, move permitted folders to trash, and select the destination.
4. Accept or edit the file name, then click **Save**.

The header chip then shows `Drive › <folder> › <name>`, and **Sync** saves new versions.
Like GitHub, a save never overwrites a version someone else changed in the meantime. You'll
be asked to **Keep mine**, **Use theirs**, or **Keep both**.

## Open existing drawings

In the sidebar's **Library → Google Drive**, click **Import from Drive…**, browse
**My Drive** or **Shared drives**, and open a folder or select a drawing. Both
`.excalidraw` and `.excalidraw.enc` open as sessions linked to their files.
Cancel or press Escape to leave the current drawing unchanged.

The app requests full Drive access for folder navigation and management. Google Drive permissions still determine which folders can be changed.

## Staying signed in

- Google's access token lives **only in memory**. It is never written to `localStorage`
  or IndexedDB.
- A token lasts about an hour. When it expires, or after you reload the page, drawchi shows
  **Reconnect Google Drive**. One click and your saves continue. Your drawings stay saved in
  the browser in the meantime.
- To revoke access completely, go to <https://myaccount.google.com/connections>, open
  drawchi, and choose **Delete all connections**.

## Limits

- **Conflict checks on Drive aren't atomic.** Before saving, drawchi checks that the file's
  version hasn't changed since you last synced. Drive has no way to make the save itself
  conditional, so if two people save within the same second or two, both saves can go
  through and the later one wins. Drive keeps the earlier version as a revision, so you can
  get it back from **History**. GitHub doesn't have this gap: it rejects the save itself.

- Shared drives are supported. Pick a folder or file from a shared drive in the Drive
  explorer. Sync, history, previews, and folder creation work there too.
- A library listing shows at most 500 files (five pages of 100). If a folder holds more,
  only the first 500 are listed.
- The app loads the Google sign-in script (`accounts.google.com`)
  only when you choose Google Drive.

## For maintainers and forks

The build inlines one public value.

| Variable | Where it comes from |
|---|---|
| `VITE_GOOGLE_CLIENT_ID` | Google Cloud → Credentials → OAuth client ID (type *Web application*). Authorized JavaScript origins: your Pages origin and `http://localhost:5173` |

Enable the **Google Drive API**. Configure the OAuth consent
screen (External) with the `https://www.googleapis.com/auth/drive` scope. This is a restricted scope and public use may require Google verification. Existing users must reconnect and grant the new permission. While the screen is in *Testing*, only the
listed test users can connect; publishing it opens Drive to everyone.

Set the client ID as a repository variable (`gh variable set VITE_GOOGLE_CLIENT_ID …`). CI,
release, and Pages builds pick it up. For local development, put it in
`web/.env.local`, which git ignores. Without it, the Google Drive option shows as *Not
configured in this build*.

The OAuth client's **secret is never used**, because the browser flow doesn't need one.
Never commit it.
