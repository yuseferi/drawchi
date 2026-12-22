import { test as base, expect, type BrowserContext, type Page } from '@playwright/test';
import type {} from '../../web/src/types/drawchi';
import { MockCloud } from '../mocks';

// Needs a real local relay (ws://localhost:4310) and a web build with VITE_COLLAB_RELAY_URL pointing at it.
// The relay must allow the preview origin (http://localhost:4300). Opt in with DRAWCHI_COLLAB_TEST=1.
const SKIP_REASON = 'Set DRAWCHI_COLLAB_TEST=1 with the local collaboration relay on ws://localhost:4310 to run live room tests.';

const test = base.extend<{ cloud: MockCloud }>({
  cloud: async ({ context }, use) => {
    const cloud = new MockCloud();
    await cloud.install(context);
    await use(cloud);
    expect(cloud.unexpected, 'unexpected external requests').toEqual([]);
  },
});

type StoredElement = { id: string; type: string; isDeleted?: boolean };
type StoredScene = { elements: StoredElement[]; files?: Record<string, { dataURL: string }> };

async function open(page: Page) { await page.goto('/'); await expect(page.getByRole('button', { name: 'New session' })).toBeVisible(); }
async function create(page: Page) { await page.getByRole('button', { name: 'New session' }).click(); await expect(page.getByRole('button', { name: 'Rename Untitled drawing' })).toBeVisible(); }

async function saveToGitHub(page: Page) {
  await page.getByRole('button', { name: 'Save to…' }).click();
  const dialog = page.getByRole('dialog');
  const next = dialog.getByRole('button', { name: 'Next' });
  await dialog.getByRole('button', { name: /^GitHub/ }).click();
  await next.click();
  await dialog.getByLabel('Paste your token').fill('valid-token');
  await next.click();
  await dialog.getByRole('button', { name: /alice\/drawings/ }).click();
  await next.click();
  await dialog.getByRole('button', { name: /diagrams/ }).click();
  await next.click();
  await next.click();
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced', { exact: true })).toBeVisible();
}

// Draw a shape with a keyboard tool. The first click lands on empty canvas so the canvas has focus
// without depending on where the room view scrolled the content.
async function draw(page: Page, tool: string, dx: number, dy: number, offset = { x: 0, y: 0 }) {
  const canvas = page.locator('.excalidraw canvas.interactive');
  await expect(canvas).toBeVisible();
  const box = (await canvas.boundingBox())!;
  await page.mouse.click(box.x + 30, box.y + box.height - 30);
  const x = box.x + box.width / 2 + offset.x, y = box.y + box.height / 2 + offset.y;
  await page.keyboard.press(tool);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + dx, y + dy, { steps: 8 });
  await page.mouse.up();
}

// Number of pixels on the static (element) canvas that differ from its top-left background pixel.
// Viewport-independent proof that something is, or is not, drawn.
async function ink(page: Page): Promise<number> {
  return page.evaluate(() => {
    const canvas = document.querySelector<HTMLCanvasElement>('.excalidraw canvas.static');
    const context = canvas?.getContext('2d');
    if (!canvas || !context) throw new Error('No static canvas');
    const { data } = context.getImageData(0, 0, canvas.width, canvas.height);
    let count = 0;
    for (let i = 4; i < data.length; i += 4) {
      if (data[i] !== data[0] || data[i + 1] !== data[1] || data[i + 2] !== data[2] || data[i + 3] !== data[3]) count++;
    }
    return count;
  });
}

async function activeId(page: Page): Promise<string> {
  const id = await page.evaluate(() => localStorage.getItem('goexcali_active_session'));
  if (!id) throw new Error('No active drawing');
  return id;
}

async function loadSession(page: Page, id: string) {
  return page.evaluate(async sessionId => {
    const session = await window.drawchi.loadSession(sessionId);
    if (!session.ok || !session.data) throw new Error(session.error ?? 'Could not load drawing');
    return { sceneJSON: session.data.sceneJSON, updatedAt: session.data.updatedAt, title: session.data.title };
  }, id);
}

async function liveTypes(page: Page, id: string): Promise<string[]> {
  const { sceneJSON } = await loadSession(page, id);
  return (JSON.parse(sceneJSON) as StoredScene).elements.filter(element => !element.isDeleted).map(element => element.type);
}

async function startRoom(page: Page) {
  await page.getByRole('button', { name: 'Share', exact: true }).click();
  await page.getByRole('button', { name: 'Start live room' }).click();
  await expect(page.getByRole('button', { name: /End live (session|room)/i })).toBeVisible();
  await expect(page.locator('.excalidraw canvas.static')).toBeVisible();
}

// Copies the invite and reads it back from the clipboard, or from the readonly fallback field.
async function inviteLink(page: Page): Promise<string> {
  await page.getByRole('button', { name: /Copy invite link/i }).click();
  let link = await page.evaluate(() => navigator.clipboard.readText()).catch(() => '');
  if (!link.includes('#room=')) link = await page.getByRole('textbox', { name: /invite|link/i }).inputValue();
  expect(link).toMatch(/#room=v1\.[a-f0-9]{32}\.[a-f0-9]{64}$/);
  return link;
}

async function newContext(browser: import('@playwright/test').Browser, baseURL: string): Promise<{ context: BrowserContext; cloud: MockCloud }> {
  const context = await browser.newContext({ baseURL, serviceWorkers: 'block' });
  const cloud = new MockCloud();
  await cloud.install(context);
  return { context, cloud };
}

test('the workspace can share snapshots without a collaboration relay', async ({ page, cloud }) => {
  test.skip(!!process.env.DRAWCHI_COLLAB_TEST, 'This check needs a web build without a relay URL.');
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Share', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Copy read-only link' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Start live room' })).toHaveCount(0);
});

test('an invalid live-room invite can return to the ordinary workspace', async ({ page, cloud }) => {
  const sockets: string[] = [];
  page.on('websocket', socket => sockets.push(socket.url()));
  await page.goto('/#room=v1.invalid');
  await expect(page.getByRole('alert')).toContainText('invite is invalid');
  expect(sockets).toEqual([]);
  await page.getByRole('button', { name: 'Back to workspace' }).click();
  await expect(page.getByRole('button', { name: 'New session' })).toBeVisible();
});

test('a guest joins, edits, and both keep the result after the host ends the room', async ({ page, context, browser, cloud }, testInfo) => {
  test.skip(!process.env.DRAWCHI_COLLAB_TEST, SKIP_REASON);
  test.setTimeout(120_000);
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  const relayURLs: string[] = [];
  const outgoing: (string | Buffer)[] = [];
  page.on('websocket', socket => {
    if (!socket.url().includes('/rooms/')) return;
    relayURLs.push(socket.url());
    socket.on('framesent', event => { outgoing.push(event.payload); });
  });
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);

  // Host: an ordinary drawing with one rectangle, saved to the session store.
  await open(page); await create(page);
  await draw(page, 'r', 120, 80);
  const id = await activeId(page);
  await expect.poll(() => liveTypes(page, id), { timeout: 5000 }).toEqual(['rectangle']);
  await saveToGitHub(page);
  const original = await loadSession(page, id);
  const initialPuts = cloud.puts;

  await startRoom(page);
  const link = await inviteLink(page);
  expect(relayURLs).toHaveLength(1);
  expect(relayURLs[0]).not.toContain(link.split('.').at(-1));
  await expect.poll(() => ink(page)).toBeGreaterThan(0);
  const hostRectangleInk = await ink(page);

  // Guest: separate browser context, same mocks.
  const guestSide = await newContext(browser, String(testInfo.project.use.baseURL ?? 'http://localhost:4300'));
  try {
    const guest = await guestSide.context.newPage();
    const guestErrors: string[] = [];
    const guestStorageRequests: string[] = [];
    guest.on('pageerror', error => guestErrors.push(error.message));
    guest.on('request', request => {
      const host = new URL(request.url()).hostname;
      if (['api.github.com', 'www.googleapis.com', 'accounts.google.com', 'apis.google.com'].includes(host)) guestStorageRequests.push(host);
    });
    await guest.goto(link);
    await expect(guest.locator('.excalidraw canvas.static')).toBeVisible();
    await expect(guest.getByRole('button', { name: /End live (session|room)/i })).toBeHidden();
    // The guest sees the host's existing drawing.
    await expect.poll(() => ink(guest), { timeout: 15000 }).toBeGreaterThan(0);
    await expect(guest.getByRole('button', { name: 'Leave live session' })).toBeVisible();

    // Participant names are shared both ways and replace the old generic label.
    await page.getByLabel('Your display name').fill('Host Person');
    await guest.getByLabel('Your display name').fill('Guest Person');
    await expect(guest.locator('.live-room-people')).toContainText('Host Person');
    await expect(page.locator('.live-room-people')).toContainText('Guest Person');

    // Guest edit: a new ellipse reaches the host.
    await draw(guest, 'o', 100, 60, { x: -260, y: -140 });
    await expect.poll(() => ink(page), { timeout: 15000 }).toBeGreaterThan(hostRectangleInk);

    // Guest deletion: select everything and delete; the host canvas empties.
    await guest.keyboard.press('ControlOrMeta+a');
    await guest.keyboard.press('Delete');
    await expect.poll(() => ink(guest)).toBe(0);
    await expect.poll(() => ink(page), { timeout: 15000 }).toBe(0);

    // A final guest edit that must survive the end of the room.
    await draw(guest, 'd', 110, 90, { x: 80, y: 40 });
    await expect.poll(() => ink(guest)).toBeGreaterThan(0);
    await expect.poll(() => ink(page), { timeout: 15000 }).toBeGreaterThan(0);
    const diamondInk = await ink(page);
    await guest.evaluate(() => {
      const image = document.createElement('canvas');
      image.width = image.height = 24;
      const ctx = image.getContext('2d')!;
      ctx.fillStyle = 'purple';
      ctx.fillRect(0, 0, 24, 24);
      const bytes = Uint8Array.from(atob(image.toDataURL().split(',')[1]), char => char.charCodeAt(0));
      const clipboardData = new DataTransfer();
      clipboardData.items.add(new File([bytes], 'live-room.png', { type: 'image/png' }));
      document.querySelector('canvas.interactive')!.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true }));
    });
    await expect.poll(() => ink(page), { timeout: 15000 }).toBeGreaterThan(diamondInk);

    // During the room the original drawing is untouched and cannot be applied to yet.
    const during = await loadSession(page, id);
    expect(during.sceneJSON).toBe(original.sceneJSON);
    expect(during.updatedAt).toBe(original.updatedAt);
    const apply = page.getByRole('button', { name: 'Apply to original' });
    await expect(apply).toHaveCount(0);

    // Host ends the room explicitly.
    await page.getByRole('button', { name: /End live (session|room)/i }).click();
    await expect(guest.getByText(/(room|session) (has )?ended/i).first()).toBeVisible({ timeout: 15000 });
    // Both sides retain the final result.
    expect(await ink(page)).toBeGreaterThan(0);
    expect(await ink(guest)).toBeGreaterThan(0);
    await expect(apply).toBeEnabled();
    expect((await loadSession(page, id)).sceneJSON).toBe(original.sceneJSON);

    // Guest saves the result as a new local drawing.
    const save = guest.getByRole('button', { name: /Save a copy/ });
    await expect(save).toBeEnabled({ timeout: 30000 });
    await save.click();
    await expect(guest.getByRole('button', { name: 'Rename Live room copy' })).toBeVisible();
    const copyId = await activeId(guest);
    await expect.poll(async () => (await liveTypes(guest, copyId)).sort(), { timeout: 5000 }).toEqual(['diamond', 'image']);
    const copy = JSON.parse((await loadSession(guest, copyId)).sceneJSON) as StoredScene;
    expect(Object.values(copy.files ?? {}).map(file => file.dataURL)).toEqual([expect.stringMatching(/^data:image\/png/)]);

    // A new upstream revision is protected by the normal sync conflict check.
    const path = [...cloud.files.keys()][0];
    const upstream = JSON.parse(original.sceneJSON);
    upstream.appState = { ...upstream.appState, viewBackgroundColor: '#fff3bf' };
    cloud.changeRemote(path, JSON.stringify(upstream));
    const remoteVersion = cloud.files.get(path);

    await apply.click();
    await expect(page.getByRole('button', { name: 'New session' })).toBeVisible();
    await expect.poll(async () => (await liveTypes(page, id)).sort(), { timeout: 5000 }).toEqual(['diamond', 'image']);
    const applied = await loadSession(page, id);
    expect(applied.title).toBe(original.title);
    expect((JSON.parse(applied.sceneJSON) as StoredScene).files).toEqual(copy.files);
    expect(cloud.puts).toBe(initialPuts);
    await page.getByRole('button', { name: 'Sync', exact: true }).click();
    await expect(page.getByRole('dialog', { name: 'Two versions of this drawing' })).toBeVisible();
    expect(cloud.files.get(path)).toEqual(remoteVersion);

    expect(guestErrors).toEqual([]);
    expect(guestStorageRequests).toEqual([]);
    expect(guestSide.cloud.unexpected, 'unexpected guest external requests').toEqual([]);
    expect(outgoing.length).toBeGreaterThan(0);
    expect(outgoing.every(frame => Buffer.isBuffer(frame))).toBe(true);
  } finally {
    await guestSide.context.close();
  }
  expect(errors).toEqual([]);
});

test('applying to the original is refused when the source changed during the room', async ({ page, context, cloud }) => {
  test.skip(!process.env.DRAWCHI_COLLAB_TEST, SKIP_REASON);
  test.setTimeout(60_000);
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await open(page); await create(page);
  await draw(page, 'r', 120, 80);
  const id = await activeId(page);
  await expect.poll(() => liveTypes(page, id), { timeout: 5000 }).toEqual(['rectangle']);

  await startRoom(page);

  // Opening another drawchi link in the same tab must not silently discard the hosted room.
  await page.evaluate(() => { window.location.hash = 'scene=v1.invalid'; });
  await expect(page.getByRole('button', { name: /End live (session|room)/i })).toBeEnabled();

  // Another writer changes the original through the bridge while the room is open.
  const changed = await page.evaluate(async sessionId => {
    const loaded = await window.drawchi.loadSession(sessionId);
    if (!loaded.ok || !loaded.data) throw new Error(loaded.error ?? 'Could not load drawing');
    const scene = JSON.parse(loaded.data.sceneJSON) as { appState?: Record<string, unknown> };
    scene.appState = { ...scene.appState, viewBackgroundColor: '#fff3bf' };
    const next = JSON.stringify(scene);
    const saved = await window.drawchi.saveSession(sessionId, next);
    if (!saved.ok) throw new Error(saved.error ?? 'Could not save drawing');
    return next;
  }, id);

  await page.getByRole('button', { name: /End live (session|room)/i }).click();
  await page.getByRole('button', { name: 'Apply to original' }).click();
  await expect(page.getByText(/original drawing changed during this room/i)).toBeVisible();
  // Still in the room view, the other writer's change is intact, and a copy is still possible.
  await expect(page.getByRole('button', { name: /Save a copy/ })).toBeVisible();
  expect((await loadSession(page, id)).sceneJSON).toBe(changed);
});
