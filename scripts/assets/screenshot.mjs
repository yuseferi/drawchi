import { chromium } from 'playwright-core';
import sharp from 'sharp';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const chrome = process.env.CHROME_PATH || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const url = process.env.DRAWVAULT_URL || 'http://127.0.0.1:4179/';
const browser = await chromium.launch({ executablePath: chrome, headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2 });
  page.on('pageerror', error => console.error('Browser error:', error.message));
  await page.goto(url);
  await page.waitForFunction(() => window.drawvault, null, { timeout: 30000 });
  await page.evaluate(async () => {
    const api = window.drawvault;
    const base = (id, type, x, y, width, height, opts = {}) => ({ id, type, x, y, width, height, angle: 0, strokeColor: '#384a40', backgroundColor: 'transparent', fillStyle: 'solid', strokeWidth: 2, strokeStyle: 'solid', roughness: 1, opacity: 100, groupIds: [], frameId: null, roundness: null, seed: id.length * 77 + x, version: 1, versionNonce: id.length * 334, isDeleted: false, boundElements: null, updated: 1, link: null, locked: false, ...opts });
    const rect = (id, x, y, w, h, color) => base(id, 'rectangle', x, y, w, h, { backgroundColor: color, roundness: { type: 3 } });
    const label = (id, x, y, value, size = 22, color = '#263b2f') => base(id, 'text', x, y, value.length * size * .6, size * 1.25, { strokeColor: color, text: value, fontSize: size, fontFamily: 2, textAlign: 'left', verticalAlign: 'top', containerId: null, originalText: value, autoResize: true, lineHeight: 1.25 });
    const arrow = (id, x, y, dx, dy) => base(id, 'arrow', x, y, Math.abs(dx), Math.abs(dy), { strokeColor: '#76937d', points: [[0, 0], [dx, dy]], lastCommittedPoint: null, startBinding: null, endBinding: null, startArrowhead: null, endArrowhead: 'arrow', elbowed: false });
    const elements = [
      label('title', 100, 125, 'From idea to a shared drawing', 32),
      label('subtitle', 102, 171, 'A little workflow for big ideas', 17, '#84968a'),
      rect('idea', 100, 225, 210, 125, '#e1f0e0'), label('idea-title', 127, 250, '01  Sketch', 22), label('idea-copy', 127, 287, 'Start anywhere', 16, '#647c6d'),
      arrow('arrow-one', 326, 287, 72, 0),
      rect('shape', 415, 225, 210, 125, '#f8efd9'), label('shape-title', 440, 250, '02  Shape', 22), label('shape-copy', 440, 287, 'Make it yours', 16, '#7c7869'),
      arrow('arrow-two', 642, 287, 72, 0),
      rect('share', 730, 225, 210, 125, '#e3ebf6'), label('share-title', 754, 250, '03  Share', 22), label('share-copy', 754, 287, 'Keep it in GitHub', 16, '#66778b'),
      arrow('arrow-three', 837, 371, -120, 95),
      rect('note', 435, 435, 270, 108, '#f6f8f2'), label('note-title', 461, 457, 'Good ideas evolve.', 20), label('note-copy', 461, 491, 'Your history comes along.', 15, '#718174'),
      label('footer', 103, 599, '✳  Make space for the next idea', 17, '#759880'),
    ];
    const scene = JSON.stringify({ type: 'excalidraw', version: 2, source: 'https://drawvault.local', elements, appState: { viewBackgroundColor: '#ffffff', scrollX: 0, scrollY: 0, zoom: { value: 1 } }, files: {} });
    for (const title of ['Product roadmap', 'Team rituals', 'Idea to launch']) {
      const created = await api.createSession(title);
      if (!created.ok) throw new Error(created.error);
      if (title === 'Idea to launch') {
        const saved = await api.saveSession(created.data.id, scene);
        if (!saved.ok) throw new Error(saved.error);
        // legacy prefix kept for data compatibility
        localStorage.setItem('goexcali_active_session', created.data.id);
      }
    }
  });
  await page.reload();
  await page.waitForFunction(() => window.drawvault, null, { timeout: 30000 });
  await page.getByText('Idea to launch', { exact: true }).first().waitFor();
  await page.locator('.excalidraw canvas').first().waitFor();
  await page.waitForTimeout(2500);
  const shot = await page.screenshot();
  await sharp(shot).png({ palette: true, quality: 95, effort: 10 }).toFile(path.join(root, 'docs/assets/screenshot-workspace.png'));
  console.log('Captured real workspace at 1440×900, device scale factor 2.');
} finally {
  await browser.close();
}
