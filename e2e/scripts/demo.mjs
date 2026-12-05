// Records the README/social demo. Run from the repo root after `make build`:
//   (cd web && npx vite preview --port 4300 --strictPort &)
//   node e2e/scripts/demo.mjs
// It prints the beat's offset inside the recording; the ffmpeg commands in
// docs/launch/demo-gif.md trim with that offset.
//
// Two things this script has to work around:
// - Playwright's video does not capture the mouse pointer, so a synthetic
//   cursor is injected into the page and follows real mouse events.
// - Excalidraw's style panel opens over the left of the canvas while an
//   element is selected, so the drawing area is kept to the right and every
//   beat ends with the selection cleared.
import { chromium } from '@playwright/test';
import { MockCloud } from '../mocks.ts';

const URL = 'http://localhost:4300';
const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined });
const created = Date.now();
const context = await browser.newContext({
  viewport: { width: 1280, height: 800 },
  deviceScaleFactor: 2,
  recordVideo: { dir: 'e2e/demo-video', size: { width: 1280, height: 800 } },
});

await context.addInitScript(() => {
  const mount = () => {
    const style = document.createElement('style');
    style.textContent = `
      #demo-cursor { position: fixed; left: 0; top: 0; z-index: 2147483647; pointer-events: none;
        filter: drop-shadow(0 2px 3px rgba(41,38,66,.35)); transition: transform 60ms linear; }
      #demo-cursor svg { display: block; }
      #demo-ring { position: fixed; left: 0; top: 0; z-index: 2147483646; width: 34px; height: 34px;
        border: 2px solid #4a47b1; border-radius: 50%; pointer-events: none; opacity: 0;
        transform: translate(-50%, -50%) scale(.2); }
      #demo-ring.on { animation: demo-ring 520ms ease-out; }
      @keyframes demo-ring {
        from { opacity: .55; transform: translate(-50%, -50%) scale(.2); }
        to { opacity: 0; transform: translate(-50%, -50%) scale(1); }
      }`;
    const cursor = document.createElement('div');
    cursor.id = 'demo-cursor';
    cursor.innerHTML = '<svg width="26" height="26" viewBox="0 0 26 26" fill="none"><path d="M4 2.6 4 21.2l5-5.4 3.4 7.3 3.7-1.7-3.4-7.1h7.4L4 2.6Z" fill="#fff" stroke="#292642" stroke-width="1.8" stroke-linejoin="round"/></svg>';
    const ring = document.createElement('div');
    ring.id = 'demo-ring';
    document.head.appendChild(style);
    document.body.append(ring, cursor);
    const at = (x, y) => {
      cursor.style.transform = `translate(${x - 3}px, ${y - 2}px)`;
      ring.style.left = `${x}px`;
      ring.style.top = `${y}px`;
    };
    document.addEventListener('mousemove', e => at(e.clientX, e.clientY), true);
    document.addEventListener('mousedown', e => {
      at(e.clientX, e.clientY);
      ring.classList.remove('on');
      void ring.offsetWidth;
      ring.classList.add('on');
    }, true);
  };
  if (document.body) mount();
  else document.addEventListener('DOMContentLoaded', mount);
});

const cloud = new MockCloud();
await cloud.install(context);
const page = await context.newPage();
await page.goto(URL);
await page.getByRole('button', { name: 'New session' }).waitFor();
await page.getByRole('button', { name: 'New session' }).click();
await page.getByRole('button', { name: 'Rename Untitled drawing' }).click();
await page.getByLabel('Session title').fill('Flow');
await page.getByLabel('Session title').press('Enter');

// Connect the mocked GitHub repo before the recorded beats, so the demo ends on
// a real Sync instead of waiting for the 30-second auto-sync.
await page.getByRole('button', { name: 'Save to…' }).click();
const dialog = page.getByRole('dialog');
await dialog.getByRole('button', { name: /^GitHub/ }).click();
await dialog.getByRole('button', { name: 'Next' }).click();
await dialog.getByLabel('Paste your token').fill('valid-token');
await dialog.getByRole('button', { name: 'Next' }).click();
await dialog.getByRole('button', { name: /alice\/drawings/ }).click();
await dialog.getByRole('button', { name: 'Next' }).click();
await dialog.getByRole('button', { name: /diagrams/ }).click();
await dialog.getByRole('button', { name: 'Next' }).click();
await dialog.getByRole('button', { name: 'Next' }).click();
await dialog.getByRole('button', { name: 'Save', exact: true }).click();
await page.locator('header').getByText('Synced').waitFor();

const shape = async (x, y, w, h, label) => {
  await page.mouse.click(x + w / 2, y + h / 2); // focus the canvas
  await page.keyboard.press('r');
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + w, y + h, { steps: 14 });
  await page.mouse.up();
  await sleep(280);
  await page.mouse.dblclick(x + w / 2, y + h / 2);
  await page.keyboard.type(label, { delay: 60 });
  await page.keyboard.press('Escape');
  await sleep(200);
  await page.keyboard.press('Escape');
  await sleep(360);
};

// The opening frame is two titled shapes; the beats are the interactions.
await shape(560, 240, 200, 100, 'Ingest');
await shape(560, 520, 200, 100, 'Warehouse');
await page.mouse.click(1050, 200);
await sleep(5200); // let the "Drawing synced." toast leave the frame

// ---- beats kept in the GIF ----
const beatStart = Date.now();

// Hand-drawn arrow, dropped deliberately off-centre: it snaps to the middle of
// each border.
await page.keyboard.press('a');
await page.mouse.move(675, 352);
await sleep(250);
await page.mouse.down();
await page.mouse.move(645, 512, { steps: 22 });
await page.mouse.up();
await sleep(240);
await page.keyboard.press('v');
await page.mouse.click(1050, 200); // empty canvas, clear of the toast and the
await sleep(900);                  // style panel that a selection opens

// Hover the right border of "Ingest": the arrow and connected-shape handles
// appear. Add the connected rectangle and label it.
await page.mouse.move(760, 292, { steps: 10 });
await sleep(900);
await page.getByRole('button', { name: 'Add connected shape' }).click({ timeout: 8000 });
await sleep(700);
await page.mouse.dblclick(900, 292);
await page.keyboard.type('Cache', { delay: 75 });
await page.keyboard.press('Escape');
await sleep(250);
await page.keyboard.press('Escape');
await page.mouse.click(1050, 200);
await sleep(700);

// Sync ends the story: the drawing lives in the repo now.
await page.locator('header').getByRole('button', { name: 'Sync', exact: true }).click();
await page.getByText('Drawing synced.').waitFor({ timeout: 15000 });
await sleep(1400);
const beatEnd = Date.now();

console.log(JSON.stringify({
  videoStartOffsetSec: +((beatStart - created) / 1000).toFixed(2),
  beatLengthSec: +((beatEnd - beatStart) / 1000).toFixed(2),
  puts: cloud.puts,
  files: [...cloud.files.keys()],
}));
await context.close();
await browser.close();
