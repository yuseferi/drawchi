# Demo GIF / video

Show how to connect two shapes with Excalidraw's arrow tool, then sync the drawing
to GitHub. Re-record after workspace UI changes so the header and sidebar stay current.

Record at **1280×800**. Keep the GIF under 2.5 MB, and export an MP4 for X/LinkedIn.

## Shot list

| Step | Beat | What must read on screen |
|---|---|---|
| 1 | Open on two titled shapes ("Ingest", "Warehouse") | The drawing is already on screen |
| 2 | Draw an arrow from "Ingest" to "Warehouse" | Hold for a beat so the connection is visible |
| 3 | Click Sync and show the confirmation | The drawing is saved to the repo |

Do not show menus, settings, or the wizard. One story: draw a connection, save it.

## Capture recipe

The recording is scripted, not hand-shot. Playwright is already a dev dependency
in `e2e/`, and `e2e/scripts/demo.mjs` drives the whole thing against the mocked
GitHub backend from `e2e/mocks.ts` — no token, no real repository, repeatable.

```sh
make build
(cd web && npx vite preview --port 4300 --strictPort &)
PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
  node e2e/scripts/demo.mjs
```

The recorder prints `videoStartOffsetSec` and `beatLengthSec`. Use the values
from your run to trim the recording:

```sh
e2e/scripts/demo-gif.sh <videoStartOffsetSec> <beatLengthSec>
```

Two things the script has to work around, both learned the hard way:

- **Playwright's video does not record the mouse pointer.** A synthetic cursor
  and click ring are injected with `addInitScript`, so hovering and clicking are
  visible. Without it the GIF looks like the shapes move themselves.
- **The drawing stays right of the sidebar and clear of the style panel.**
  Excalidraw opens a properties panel over the left of the canvas while an
  element is selected, so clear the selection before syncing.

GIF compression: encode a per-video palette (`palettegen`) and dither with
`bayer`; the default palette turns the violet UI into mush. 960px wide at 15fps
lands around 1 MB for seven seconds, which is the budget.

## Where each file goes

- `docs/assets/demo.gif` — posts and galleries that support GIFs.
- `docs/assets/demo.mp4` — Show HN comment, Reddit, LinkedIn, X.
- `docs/assets/demo-poster.png` — first frame, for pages that don't autoplay.
- Product Hunt gallery — upload the GIF (PH accepts it) plus the poster.

## Rules

- Pointer events must be visible in the recording (Playwright records the cursor
  by default in the video; verify it).
- No browser chrome, no OS windows.
- One continuous take; cuts read as trickery.
- Re-record when the UI changes — a stale demo is worse than a screenshot.

## Reality check

If the GIF ends up over ~4 MB, cut beats rather than frames: the sync beat is the
one to drop, since "Saved" is the least surprising part.
