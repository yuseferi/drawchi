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
    const base = (id, type, x, y, width, height, opts = {}) => ({ id, type, x, y, width, height, angle: 0, strokeColor: '#46415e', backgroundColor: 'transparent', fillStyle: 'solid', strokeWidth: 2, strokeStyle: 'solid', roughness: 1, opacity: 100, groupIds: [], frameId: null, roundness: null, seed: id.length * 77 + x, version: 1, versionNonce: id.length * 334, isDeleted: false, boundElements: null, updated: 1, link: null, locked: false, ...opts });
    const rect = (id, x, y, w, h, color) => base(id, 'rectangle', x, y, w, h, { backgroundColor: color, roundness: { type: 3 } });
    const label = (id, x, y, value, size = 22, color = '#292642') => base(id, 'text', x, y, value.length * size * .6, size * 1.25, { strokeColor: color, text: value, fontSize: size, fontFamily: 2, textAlign: 'left', verticalAlign: 'top', containerId: null, originalText: value, autoResize: true, lineHeight: 1.25 });
    const arrow = (id, x, y, dx, dy) => base(id, 'arrow', x, y, Math.abs(dx), Math.abs(dy), { strokeColor: '#8984ce', points: [[0, 0], [dx, dy]], lastCommittedPoint: null, startBinding: null, endBinding: null, startArrowhead: null, endArrowhead: 'arrow', elbowed: false });
    const elements = [
      label('title', 100, 125, 'From idea to a shared drawing', 32),
      label('subtitle', 102, 171, 'A little workflow for big ideas', 17, '#817d9c'),
      rect('idea', 100, 225, 210, 125, '#e9e8ff'), label('idea-title', 127, 250, '01  Sketch', 22), label('idea-copy', 127, 287, 'Start anywhere', 16, '#625f76'),
      arrow('arrow-one', 326, 287, 72, 0),
      rect('shape', 415, 225, 210, 125, '#f8eddf'), label('shape-title', 440, 250, '02  Shape', 22), label('shape-copy', 440, 287, 'Make it yours', 16, '#716775'),
      arrow('arrow-two', 642, 287, 72, 0),
      rect('share', 730, 225, 210, 125, '#e6edff'), label('share-title', 754, 250, '03  Share', 22), label('share-copy', 754, 287, 'Keep it in GitHub', 16, '#626c8b'),
      arrow('arrow-three', 837, 371, -120, 95),
      rect('note', 435, 435, 270, 108, '#f7f5ff'), label('note-title', 461, 457, 'Good ideas evolve.', 20), label('note-copy', 461, 491, 'Your history comes along.', 15, '#706b86'),
      label('footer', 103, 599, '✳  Make space for the next idea', 17, '#6965db'),
    ];
    const scene = JSON.stringify({ type: 'excalidraw', version: 2, source: 'https://drawvault.local', elements, appState: { viewBackgroundColor: '#ffffff', scrollX: 0, scrollY: 0, zoom: { value: 1 } }, files: {} });
    for (const [title, tags] of [['Product roadmap', ['planning', 'team']], ['Team rituals', ['team']], ['System architecture', ['engineering']], ['Idea to launch', ['planning', 'team']], ['Research notes', ['research']]]) {
      const created = await api.createSession(title);
      if (!created.ok) throw new Error(created.error);
      const tagged = await api.setSessionTags(created.data.id, JSON.stringify(tags));
      if (!tagged.ok) throw new Error(tagged.error);
      if (title === 'Idea to launch') {
        const saved = await api.saveSession(created.data.id, scene);
        if (!saved.ok) throw new Error(saved.error);
      }
    }
  });
  await page.reload();
  await page.waitForFunction(() => window.drawvault, null, { timeout: 30000 });
  await page.getByText('Idea to launch', { exact: true }).first().waitFor();
  await page.getByText('Idea to launch', { exact: true }).first().click();
  await page.locator('.excalidraw canvas').first().waitFor();
  await page.waitForTimeout(2500);
  const shot = await page.screenshot();
  await sharp(shot).png({ palette: true, quality: 95, effort: 10 }).toFile(path.join(root, 'docs/assets/screenshot-workspace.png'));
  // Stub only the connection methods for a deterministic, offline example. No real token or GitHub requests.
  await page.evaluate(() => {
    const api = window.drawvault;
    api.listRepos = async () => ({ ok: true, data: [{ fullName: 'studio/diagrams', private: true, canPush: true, defaultBranch: 'main' }] });
    api.listBranches = async () => ({ ok: true, data: ['main'] });
    api.listFolders = async () => ({ ok: true, data: [{ path: 'diagrams', excalidrawCount: 4 }] });
    api.testConnection = async () => ({ ok: true, data: { checks: [
      { id: 'token', status: 'pass', message: 'Token is valid.' },
      { id: 'repo', status: 'pass', message: 'Repository found.' },
      { id: 'branch', status: 'pass', message: 'Branch main is available.' },
      { id: 'write', status: 'pass', message: 'Contents read and write access confirmed.' },
    ] } });
  });
  await page.getByRole('button', { name: 'GitHub settings' }).click();
  await page.locator('#github-token').fill('github_pat_example_not_a_real_token');
  await page.locator('#github-repository').fill('studio/diagrams');
  await page.locator('#github-branch').fill('main');
  await page.getByRole('button', { name: 'Test connection' }).click();
  await page.getByText('Ready to connect').waitFor();
  await page.waitForTimeout(1200);
  await sharp(await page.screenshot()).png({ palette: true, quality: 95, effort: 10 }).toFile(path.join(root, 'docs/assets/screenshot-github-settings.png'));
  console.log('Captured workspace and mocked connection checklist at 1440×900, device scale factor 2.');
} finally {
  await browser.close();
}
