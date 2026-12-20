# Google Drive

drawchi can save each drawing as an `.excalidraw` file in your Google Drive. Everything
runs in your browser: drawchi has no server, so Google sends your Drive data only to this
page.

## Save a drawing to Drive

1. Click **Save to…** (or the location chip in the header) and choose **Google Drive**.
2. Click **Continue with Google**, pick your account, and allow access. drawchi asks for the
   `drive.file` scope, so it can only see drawings and folders it creates or that you pick.
3. Open the folder explorer to create a folder, move folders drawchi created to trash, or use
   **Choose folder in Google Drive…** to pick any folder with Google Picker (including shared
   drives). The explorer lists only folders drawchi created or you picked.
4. Accept or edit the file name, then click **Save**.

The header chip then shows `Drive › <folder> › <name>`, and **Sync** saves new versions.
Like GitHub, a save never overwrites a version someone else changed in the meantime. You'll
be asked to **Keep mine**, **Use theirs**, or **Keep both**.

## Open existing drawings

In the sidebar's **Library → Google Drive**, click **Import from Drive…**, pick a
`.excalidraw` file from My Drive or a shared drive in Google Picker, and it opens as a session
linked to that file. Picking a file with Google Picker grants drawchi access to that file.

drawchi uses the `drive.file` scope, so it can only read and change files and folders it created
or that you picked. The library listing therefore shows only those drawings, not every
`.excalidraw` file in your Drive. To work with an existing file, pick it with **Import from
Drive…**; to save into an existing folder, pick it with **Choose folder in Google Drive…**.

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

- Shared drives are supported when you pick a folder or file from a shared drive in the Drive
  picker; sync, history, previews, and folder creation work there too. Listing all shared drives
  from the folder explorer isn't available under `drive.file`.
- A library listing shows at most 500 files (five pages of 100). If a folder holds more,
  only the first 500 are listed.
- Google loads its sign-in and picker scripts (`accounts.google.com`, `apis.google.com`)
  only when you choose Google Drive.

## For maintainers and forks

The build needs three public values, which are inlined at build time:

| Variable | Where it comes from |
|---|---|
| `VITE_GOOGLE_CLIENT_ID` | Google Cloud → Credentials → OAuth client ID (type *Web application*). Authorized JavaScript origins: your Pages origin and `http://localhost:5173` |
| `VITE_GOOGLE_API_KEY` | Credentials → API key, restricted to the **Google Picker API** and your HTTP referrers |
| `VITE_GOOGLE_APP_ID` | The project **number** shown on the Cloud console dashboard |

Enable the **Google Drive API** and **Google Picker API**. Configure the OAuth consent
screen (External) with the `https://www.googleapis.com/auth/drive.file` scope. This is a
non-sensitive scope, so publishing the app does not require Google verification or a CASA
security assessment. Publish the consent screen to remove the "Google hasn't verified this app"
warning for users. While the screen is in *Testing*, only the listed test users can connect.
Existing users must reconnect and grant the new permission.

Set the values as repository variables (`gh variable set VITE_GOOGLE_CLIENT_ID …`). CI,
release, and Pages builds pick them up. For local development, put them in
`web/.env.local`, which git ignores. Without them, the Google Drive option shows as *Not
configured in this build*.

The OAuth client's **secret is never used**, because the browser flow doesn't need one.
Never commit it.
