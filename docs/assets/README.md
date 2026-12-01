# drawchi assets

| Asset | Purpose | Dimensions |
| --- | --- | --- |
| `logo-light.svg` | Wordmark for light backgrounds | 500 × 110 viewBox |
| `logo-dark.svg` | Wordmark for dark backgrounds | 500 × 110 viewBox |
| `mark.svg` | Drawing vault mark: sketch-tool diamond in a hand-drawn vault ring | 100 × 100 viewBox |
| `mark.png` | Raster brand mark | 512 × 512 |
| `favicon.svg`, `favicon-32.png` | Browser icons | 100 × 100 viewBox, 32 × 32 |
| `apple-touch-icon.png` | iOS home-screen icon | 180 × 180 |
| `maskable-512.png` | Mask-safe icon, with a violet full-bleed background | 512 × 512 |
| `hero.png` | README banner | 1600 × 640 |
| `social-preview.png` | GitHub social preview | 1280 × 640 |
| `architecture.png` | Browser, Go Wasm, storage and GitHub diagram | 1600 × 720 |
| `screenshot-workspace.png` | Real workspace with sample sessions and a diagram | 2880 × 1800 |
| `screenshot-wizard.png` | Save to… wizard, GitHub review step | 1440 × 900 |
| `demo.gif` | README demo: hover-to-connect, arrow snapping, sync confirmation | 960 × 600, 6 s |
| `demo.mp4` | Same take for Show HN, Reddit, Product Hunt and social posts | 1280 × 800, H.264 |
| `demo-poster.png` | First frame, for places that don't autoplay | 1280 × 800 |

## Regenerate

From the repository root, install the asset tooling and render the illustrated assets:

```sh
npm --prefix scripts/assets ci
npm --prefix scripts/assets run render
```

This also updates `web/public/favicon.svg` and the inline PNG fallback links in `web/index.html`. The mark glyph uses one white stroke color; the in-app glyph inherits its surrounding color for light and dark contexts.

To capture the workspace, build and serve the application in one terminal:

```sh
make build
cd web && npx vite preview --host 127.0.0.1 --port 4182
```

In another terminal, from the repository root:

```sh
TOK="$(gh auth token)" DRAWCHI_URL=http://127.0.0.1:4182/ npm --prefix scripts/assets run screenshot
```

The script launches a fresh headless Chrome context, seeds five tagged sessions, and captures the workspace at 1440 × 900 with device scale factor 2. With `TOK` set it also captures the empty token step and uses the private throwaway `yuseferi/drawchi-e2e` repository to reach the review step; it never presses Save here. No token appears in the screenshots. Without `TOK`, only the workspace is captured. Set `CHROME_PATH` to use another Chrome installation. Stop the preview server after capture.

To re-record the demo, serve the build and run the recorder, then trim with its
printed offsets (details in `docs/launch/demo-gif.md`):

```sh
make build
(cd web && npx vite preview --port 4300 --strictPort &)
PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
  node e2e/scripts/demo.mjs
e2e/scripts/demo-gif.sh <videoStartOffsetSec> <beatLengthSec>
```
