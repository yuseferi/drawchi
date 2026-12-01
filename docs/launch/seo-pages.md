# SEO landing pages

Three pages aimed at queries people actually type. Each should be static HTML in
`web/public/` using `pages.css` (same header/footer as `about.html`), with a real
H1, copy a human would write, and links back to the app. No doorway pages, no
duplicated paragraphs across the three.

Technical prerequisites are handled separately: canonical URLs, per-page
`og:*`, `sitemap.xml`, `robots.txt`.

## 1. `/excalidraw-alternative.html`

**Target queries:** "excalidraw alternative", "excalidraw version history",
"excalidraw save to github"

**Title:** `An Excalidraw alternative that keeps your files in your repo · drawchi`
**Meta description:** `drawchi is an Excalidraw-based workspace with version history, tags and GitHub or Drive storage. Same editor, standard .excalidraw files, no account.`

**H1:** An Excalidraw alternative for people who keep their own files

Sections:
1. What's the same — the editor, shortcuts, file format, so any `.excalidraw`
   opens in both directions.
2. What's different — many drawings with tags, revision history, conflict-aware
   sync, GitHub/Drive targets, offline PWA, CLI and MCP.
3. When to stay on excalidraw.com — one-off sketches, live collaboration,
   nothing to install. Link it; being honest here builds trust and costs nothing.
4. A three-step "move your drawings in" (export `.excalidraw`, import, save to a
   repo).
5. Short comparison table (reuse the README table, don't inflate it).

CTA: "Open drawchi" + "Read the storage docs".

## 2. `/self-hosted-diagramming.html`

**Target queries:** "self hosted miro alternative", "self hosted diagram tool",
"excalidraw self hosted with storage"

**Title:** `Self-hosted diagramming with Excalidraw and your own storage · drawchi`
**Meta description:** `Run drawchi as a static site: diagrams are stored in GitHub, Google Drive or the browser. No database, no server, optional encryption, MIT licensed.`

**H1:** Self-hosted diagramming without a database

Sections:
1. The deployment shape — static files, Go compiled to WebAssembly, no backend.
   Build once, serve from any static host or your own nginx.
2. Where data lives — repo, Drive, or the visitor's browser; what each implies.
3. Secrets and scopes — GitHub fine-grained token, Drive `drive.file`, and what
   the host can and cannot see.
4. Encryption — passphrase-derived key, AES-GCM, uploaded ciphertext only.
5. What it is not — no real-time multi-user editing; pair it with Excalidraw for
   live sessions.
6. Deploy steps (point at `docs/deployment.md` rather than duplicating it).

CTA: "Read the deployment guide" (GitHub) + "Open the hosted version".

## 3. `/excalidraw-mcp.html`

**Target queries:** "excalidraw mcp", "mcp server diagrams", "let claude draw
diagrams", "ai agent generate excalidraw"

**Title:** `An Excalidraw MCP server: let agents draw into your own repo · drawchi`
**Meta description:** `drawchi ships an MCP server so AI agents can create and edit .excalidraw diagrams that land in your GitHub repo or Drive, versioned like any other file.`

**H1:** Let your agent draw, in files you keep

Sections:
1. What the MCP server exposes — create a diagram from a description, read an
   existing scene, lay out nodes and edges, save back to the configured storage.
2. Why files and not a screenshot — the result is editable and diffs in git.
3. Setup — `drawchi mcp` and the client config block (copy from `docs/mcp.md`,
   keep it current).
4. Example session — a realistic prompt and the resulting committed file.
5. Limits — layout quality, no live preview while the agent edits.

CTA: "Read the MCP docs" + "Install drawchi".

## Content hygiene

- Each page: one H1, sentence-case H2s, no "revolutionary", no invented numbers,
  no fake testimonials.
- Link between the three pages where it's genuinely useful, and to
  `about.html`, `privacy.html`, and the repo.
- Update `sitemap.xml` when these ship; they shouldn't exist in the sitemap
  before they exist.
- Re-check `llms.txt` so agent crawlers see the same facts.

## Prioritisation

Page 3 has the least competition and the most intent — people searching for an
Excalidraw MCP server want exactly this. Page 2 is the strongest differentiator
for self-hosters. Page 1 is the highest volume but the most contested; it's worth
having, not worth optimising for months.
