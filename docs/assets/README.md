# drawvault assets

| Asset | Purpose | Dimensions |
| --- | --- | --- |
| `logo-light.svg` | Wordmark for light backgrounds | 500 × 110 viewBox |
| `logo-dark.svg` | Wordmark for dark backgrounds | 500 × 110 viewBox |
| `mark.svg` | Standalone brand mark | 100 × 100 viewBox |
| `mark.png` | Raster brand mark | 512 × 512 |
| `hero.png` | README banner | 1600 × 640 |
| `social-preview.png` | GitHub social preview | 1280 × 640 |
| `architecture.png` | Browser, Go Wasm, storage and GitHub diagram | 1600 × 720 |
| `screenshot-workspace.png` | Real workspace with sample sessions and a diagram | 2880 × 1800 |
| `screenshot-github-settings.png` | GitHub settings with an example connection checklist | 2880 × 1800 |

## Regenerate

From the repository root, install the asset tooling and render the illustrated assets:

```sh
npm --prefix scripts/assets ci
npm --prefix scripts/assets run render
```

To capture the workspace, build and serve the application in one terminal:

```sh
make build
cd web && npx vite preview --host 127.0.0.1 --port 4179
```

In another terminal, from the repository root:

```sh
npm --prefix scripts/assets run screenshot
```

The screenshot script launches a fresh headless Chrome context, seeds five tagged sessions through the `window.drawvault` Go bridge, reloads and captures at 1440 × 900 with device scale factor 2. The GitHub settings screenshot uses an explicitly fake token and mocked connection responses; its passing checklist is illustrative, not a live connection. It does not access your regular browser profile or send the token to GitHub. Set `CHROME_PATH` to use another Chrome installation, or `DRAWVAULT_URL` to use a different preview URL. PNGs are palette-compressed by Sharp; fonts and rendering can vary slightly across systems. Stop the preview server after capture.

| `screenshot-wizard.png` | 1440×900 | Save to… wizard, review step (captured from the e2e walkthrough) |
