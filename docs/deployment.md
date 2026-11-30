# Deployment

drawvault builds to a folder of static files (`web/dist`). Any static host can serve it.

## GitHub Pages (this repository)

The release workflow deploys every release to <https://yuseferi.github.io/drawvault/>.
To redeploy an existing release by hand, run **Actions → Deploy Pages → Run workflow** with its tag, for example `v0.2.0`.

One-time repository settings:

1. **Settings → Pages → Build and deployment → Source: GitHub Actions.**
2. **Settings → Environments → github-pages:** allow deployments from `main` and from tags
   matching `v*`. The release workflow deploys from the tag it creates.

If the **pages** job of a release run fails, don't use **Re-run failed jobs**. The re-run
uploads a second build artifact, and the deploy step then refuses to pick between the two.
Run **Deploy Pages** with the release tag instead.

## GitHub Pages on your fork

1. Fork the repo and set **Pages → Source: GitHub Actions** as above.
2. If the fork is not named `drawvault`, update `BASE_PATH` in `.github/workflows/release.yml`,
   `.github/workflows/pages.yml`, and `.goreleaser.yaml` to `/<your-repo-name>/`. For a user or org site (`<you>.github.io`),
   use `/`.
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
  module. drawvault then falls back to a slower load, which still works.
- **Enable compression.** `drawvault.wasm` is about 10 MB raw and about 3 MB with gzip or brotli.
- **Cache hashed assets** (`assets/*`) for a long time. `drawvault.wasm` and `wasm_exec.js`
  are not content-hashed, so give them a short cache or revalidate them.
- HTTPS, or `localhost` for development. Browsers restrict IndexedDB in some insecure
  contexts.

You can also download `drawvault-web_<version>.tar.gz` from a
[release](https://github.com/yuseferi/drawvault/releases). It is built for `/drawvault/`; if you
serve from somewhere else, rebuild with your own `BASE_PATH`.

### Examples

**nginx**

```nginx
location /drawvault/ {
    alias /srv/drawvault/;
    types { application/wasm wasm; }
    gzip on; gzip_types application/wasm application/javascript text/css;
}
```

**Caddy**

```caddy
example.com {
    handle_path /drawvault/* {
        root * /srv/drawvault
        encode zstd gzip
        file_server
    }
}
```

**Netlify / Cloudflare Pages / Vercel:** build command `npm --prefix web ci && BASE_PATH=/ make build`,
output directory `web/dist`. The build image needs Go. If it doesn't have it, build in CI and
upload `web/dist`.

## Storage is per origin

Sessions live in the browser storage of the origin that served the app. Moving from
`localhost:5173` to GitHub Pages, or between two domains, starts with an empty workspace.
Push your sessions to GitHub first, then pull them on the new origin.
