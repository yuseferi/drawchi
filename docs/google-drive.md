# Google Drive

drawchi can save each drawing as an `.excalidraw` file in your Google Drive. Everything
runs in your browser: drawchi has no server, so Google sends your Drive data only to this
page.

## Save a drawing to Drive

1. Click **Save to…** (or the location chip in the header) and choose **Google Drive**.
2. Click **Continue with Google**, pick your account, and allow access. drawchi asks for
   a single permission, **"See, edit, create, and delete only the specific Google Drive files
   you use with this app"** (`drive.file`).
3. Pick a folder with Google's folder picker, keep **My Drive**, or type a name under
   **New folder** and click **Create folder**. drawchi creates the folder in your Drive and
   selects it.
4. Accept or edit the file name, then click **Save here**.

The header chip then shows `Drive › <folder> › <name>`, and **Sync** saves new versions.
Like GitHub, a save never overwrites a version someone else changed in the meantime. You'll
be asked to **Keep mine**, **Use theirs**, or **Keep both**.

## Open existing drawings

In the sidebar's **Library → Google Drive**, click **Import from Drive…**, pick a
`.excalidraw` file, and it opens as a session linked to that file.

Because drawchi only has `drive.file` access, it can see only the files it created and
the files you pick. It cannot browse or read the rest of your Drive.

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
  picker; sync, history, previews, and folder creation work there too.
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
screen (External) with the `drive.file` scope. While the screen is in *Testing*, only the
listed test users can connect; publishing it opens Drive to everyone.

Set the values as repository variables (`gh variable set VITE_GOOGLE_CLIENT_ID …`). CI,
release, and Pages builds pick them up. For local development, put them in
`web/.env.local`, which git ignores. Without them, the Google Drive option shows as *Not
configured in this build*.

The OAuth client's **secret is never used**, because the browser flow doesn't need one.
Never commit it.
