# Product Hunt

## Listing

**Name:** drawchi

**Tagline (60 chars max):** `Every diagram, versioned.` (24)

Alternative taglines if you want more literal:
- `An Excalidraw workspace for your repo` (38)
- `Diagrams that live in GitHub or Drive, not Downloads` (54)

**Description:**

drawchi is a local-first workspace around the Excalidraw editor. Every drawing
gets a title, tags, and a version history, and is saved to your browser, a GitHub
repo, or Google Drive as a standard `.excalidraw` file. No account, no server, no
analytics, no ads. Works offline, optionally encrypts the copies it uploads, and
ships a CLI plus an MCP server so agents can create diagrams in the same place
your files already live. Free and MIT.

**Topics:** Productivity, Design Tools, Open Source, Developer Tools,
Privacy

**Links:** https://drawchi.app · https://github.com/yuseferi/drawchi

## Gallery (order matters)

1. **Hero:** full workspace, sidebar with tagged sessions, canvas with a real
   diagram. Caption: "A home for every diagram."
2. **Save to a repo:** the Save to… wizard on the GitHub step. Caption: "Your
   drawings in your own repo."
3. **History drawer** with a restored revision. Caption: "Version history, no
   spreadsheet of filenames."
4. **Quick-connect GIF:** hover a shape border → arrow → connected rectangle.
   Caption: "Connect shapes without leaving the canvas." (Use the demo GIF from
   `demo-gif.md`; PH supports GIF in the gallery.)
5. **Offline / installed PWA.** Caption: "Works on a plane."

Do not put small text in the images; everything is viewed at ~300px wide.

## First comment (maker comment)

Hi — I'm Yusef. I kept losing diagrams: an Excalidraw tab, a Downloads folder,
and a repo with three files called `diagram-final.excalidraw`.

drawchi keeps the editor I like and fixes the part around it. Drawings become
files with names, tags, and history, saved where they belong — a GitHub repo next
to the code, a Drive folder next to the doc, or the browser if it's not ready to
be shared. There's no drawchi server, which is why nothing is tracked and why you
can host it yourself.

The parts I'm proudest of are boring: conflict detection instead of silently
overwriting, optional encryption before upload, and a sync engine that survives
being offline for a week.

Ask me anything about the storage model or the GitHub token scope.

## Launch-day checklist

- First 2–4 hours: reply to every comment with substance, not "thanks".
- Pin a comment linking the 30-second GIF.
- Don't ask for upvotes anywhere; PH penalises it and it reads badly.
- Post at 00:01 PT for a full day on the front page.
- Have the OSS repo's README updated before launch; PH traffic goes straight to it.

## Assets to have ready

- 1200×630 social card (`web/public/og.png`) — link previews
- 1280×800 workspace screenshot (repo already has
  `docs/assets/screenshot-workspace.png`)
- 15-second GIF / MP4 (see `demo-gif.md`)
- A short reply template for "how is this different from Excalidraw+?" — see
  `show-hn.md`.
