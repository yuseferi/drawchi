# Deployment

drawchi builds to a folder of static files (`web/dist`). Any static host can serve it.

## GitHub Pages (this repository)

The release workflow deploys every release to <https://drawchi.app/>, a custom domain
on GitHub Pages, so the app is built for the root path (`BASE_PATH=/`). The domain is set in
**Settings → Pages → Custom domain**, with **Enforce HTTPS** on. Its DNS points at GitHub
Pages (four `A` and four `AAAA` records on the apex, plus a `www` CNAME), and the domain is
verified for the account under **github.com/settings/pages**. The old
`yuseferi.github.io/drawchi/` address redirects there.
To redeploy an existing release by hand, run **Actions → Deploy Pages → Run workflow** with its tag, for example `v0.2.0`.

One-time repository settings:

1. **Settings → Pages → Build and deployment → Source: GitHub Actions.**
2. **Settings → Environments → github-pages:** allow deployments from `main` and from tags
   matching `v*`. The release workflow deploys from the tag it creates.

If the **pages** job fails after the release is published, choose **Re-run failed jobs**.
The retry deploys the existing release tag and selects its own `github-pages-<attempt>`
artifact, even if artifacts from earlier attempts are still listed.

Rerunning an older run uses its original workflow, which may still use the old artifact
name. For those runs, or if a retry still fails, run **Deploy Pages** with the
already-published tag to start a fresh deployment without creating a release.

## GitHub Pages on your fork

1. Fork the repo and set **Pages → Source: GitHub Actions** as above.
2. Set `BASE_PATH` in `.github/workflows/release.yml`, `.github/workflows/pages.yml`, and
   `.goreleaser.yaml` to match where the fork is served: `/<your-repo-name>/` for a project
   page at `<you>.github.io/<repo>/`, or `/` for a custom domain or a user/org site.
3. Optional: set the Google Drive variables (see [google-drive.md](google-drive.md#for-maintainers-and-forks)).
   Without them, Drive shows as *Not configured*.
4. Merge a `feat:` or `fix:` commit to `main`, or run **Actions → Release → Run workflow** with a version such as `v0.1.0`.
   This creates a release and deploys it to Pages.

## Any other static host

```sh
npm --prefix web ci
BASE_PATH=/ make build          # or the sub-path you serve from, with a trailing slash
```

Upload the contents of `web/dist`. Requirements:

- **Serve `.wasm` as `application/wasm`.** Otherwise the browser cannot stream-compile the
  module. drawchi then falls back to a slower load, which still works.
- **Enable compression.** `drawchi.wasm` is about 10 MB raw and about 3 MB with gzip or brotli.
- **Cache hashed assets** (`assets/*`) for a long time. `drawchi.wasm` and `wasm_exec.js`
  are not content-hashed, so give them a short cache or revalidate them.
- HTTPS, or `localhost` for development. Browsers restrict IndexedDB in some insecure
  contexts.

You can also download `drawchi-web_<version>.tar.gz` from a
[release](https://github.com/yuseferi/drawchi/releases). It is built for the root path (`/`).
To serve it from a sub-path such as `/drawchi/` (as in the examples below), rebuild with
`BASE_PATH=/drawchi/ make build`.

### Examples

**nginx**

```nginx
location /drawchi/ {
    alias /srv/drawchi/;
    types { application/wasm wasm; }
    gzip on; gzip_types application/wasm application/javascript text/css;
}
```

**Caddy**

```caddy
example.com {
    handle_path /drawchi/* {
        root * /srv/drawchi
        encode zstd gzip
        file_server
    }
}
```

**Netlify / Cloudflare Pages / Vercel:** build command `npm --prefix web ci && BASE_PATH=/ make build`,
output directory `web/dist`. The build image needs Go. If it doesn't have it, build in CI and
upload `web/dist`.

## Optional live collaboration

The workspace does not require a relay. To enable **Share → Start live room**, deploy the
Node relay separately and set `VITE_COLLAB_RELAY_URL` before building the static app. The
configured URL is public. For example, if your app is at `https://drawchi.example`:

```sh
npm --prefix collaboration-relay ci
HOST=127.0.0.1 PORT=8787 ALLOWED_ORIGINS=https://drawchi.example npm --prefix collaboration-relay start
```

Put an HTTPS reverse proxy in front of port 8787 with WebSocket upgrades enabled. Use an
exact origin allowlist (comma-separated for multiple sites, without trailing slashes).
Configure your build with `VITE_COLLAB_RELAY_URL=wss://relay.example`. For GitHub Actions
release and Pages builds, set it as a repository variable. For local development use
`ws://localhost:8787` and add your local app's origin to `ALLOWED_ORIGINS`.

The relay limits rooms and connections per client address. To make those limits apply
per visitor behind a reverse proxy, bind the relay so only the proxy can reach it, set
`TRUSTED_PROXY_ADDRESS` to the proxy's socket address, and have the proxy overwrite
`X-Real-IP` with the visitor's address. The allowlist blocks cross-origin browser access;
it is not an authentication mechanism for non-browser clients.

The relay serves `GET /healthz`, holds rooms in memory, and forwards only encrypted room
traffic. A room supports up to eight participants including the host and a 5 MiB maximum
message size. A client leaving or disconnecting stops receiving updates; if the host
leaves, the room ends for everyone.
The last visible canvas stays available for an explicit save as long as the browser tab
remains open. A relay restart ends every room. Avoid logging the room path in your proxy;
it contains the room identifier. The encryption key stays in the link fragment and is
never sent to the relay.

With Node 26 and the relay dependencies installed, run `make test-collaboration` to check
relay behavior and browser message encryption without starting the workspace.
To exercise the room in two browser contexts, build with `VITE_COLLAB_RELAY_URL=ws://localhost:4310`
and run `DRAWCHI_COLLAB_TEST=1 npx playwright test tests/live-room.spec.ts` from `e2e/`.
Playwright starts the local relay for this check.

## Storage is per origin

Sessions live in the browser storage of the origin that served the app. Moving from
`localhost:5173` to GitHub Pages, or between two domains, starts with an empty workspace.
Push your sessions to GitHub first, then pull them on the new origin.
