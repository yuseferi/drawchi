# Demo GIF / video

The product's best three seconds are the new connect-shapes interaction: hover a
border, an arrow appears, a rectangle arrives already joined. A GIF of that
outperforms any screenshot in a README, a Show HN comment, a Reddit post, and a
Product Hunt gallery.

Target: **12–15 s, 1280×800, under 2.5 MB** as GIF, plus an MP4 for X/LinkedIn.

## Shot list

| Time | Beat | What must read on screen |
|---|---|---|
| 0.0–2.0 s | A drawing already has two titled shapes ("Ingest", "Warehouse") | It's a real drawing, not a blank canvas |
| 2.0–5.5 s | Hover the border of "Ingest"; the arrow handle appears; click it | The pointer is visible; the hover affordance is unmistakable |
| 5.5–8.0 s | Drag the arrow's end onto "Warehouse"; it snaps to the middle of the edge | The snap is the payoff — hold for a beat so the eye sees it |
| 8.0–11.0 s | Hover the border again, click the connected-shape handle; a new box appears joined by an arrow; type "Cache" | Typing shows it's a normal editable shape |
| 11.0–13.5 s | Press the sync shortcut / click Push; header flips to "Saved" | Answers "where did it go?" without a caption |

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

It prints the offset of the beat inside the recording, for example
`{"videoStartOffsetSec":9.97,"beatLengthSec":6.9,...}`. Feed those to the
converter:

```sh
e2e/scripts/demo-gif.sh 9.97 6.9      # writes docs/assets/demo.{gif,mp4}, demo-poster.png
FPS=20 WIDTH=1100 e2e/scripts/demo-gif.sh 9.97 6.9   # overrides
```

Two things the script has to work around, both learned the hard way:

- **Playwright's video does not record the mouse pointer.** A synthetic cursor
  and click ring are injected with `addInitScript`, so hovering and clicking are
  visible. Without it the GIF looks like the shapes move themselves.
- **The drawing stays right of the sidebar and clear of the style panel.**
  Excalidraw opens a properties panel over the left of the canvas while an
  element is selected, and every quick-add click is a real click at a coordinate
  — so each beat ends by clearing the selection before the next one starts.

GIF compression: encode a per-video palette (`palettegen`) and dither with
`bayer`; the default palette turns the violet UI into mush. 960px wide at 15fps
lands around 1 MB for seven seconds, which is the budget.

## Where each file goes

- `docs/assets/demo.gif` — README, directly under the hero paragraph.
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
