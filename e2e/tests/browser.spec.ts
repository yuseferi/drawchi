import { test as base, expect, type Page } from '@playwright/test';
import { MockCloud } from '../mocks';
import { execFileSync } from 'node:child_process';

const test = base.extend<{ cloud: MockCloud }>({
  cloud: async ({ context }, use) => {
    const cloud = new MockCloud();
    await cloud.install(context);
    await use(cloud);
    expect(cloud.unexpected, 'unexpected external requests').toEqual([]);
  },
});

async function open(page: Page) { await page.goto('/'); await expect(page.getByRole('button', { name: 'New session' })).toBeVisible(); }
async function create(page: Page) { await page.getByRole('button', { name: 'New session' }).click(); await expect(page.getByRole('button', { name: 'Rename Untitled drawing' })).toBeVisible(); }
async function draw(page: Page) {
  const canvas = page.locator('.excalidraw canvas.interactive');
  await expect(canvas).toBeVisible();
  const box = (await canvas.boundingBox())!;
  await page.keyboard.press('r');
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down(); await page.mouse.move(box.x + box.width / 2 + 80, box.y + box.height / 2 + 60, { steps: 8 }); await page.mouse.up();
}
async function github(page: Page) {
  await page.getByRole('button', { name: 'Save to…' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('button', { name: /^GitHub/ }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByLabel('Paste your token').fill('valid-token');
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: /alice\/drawings/ }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await expect(dialog.getByRole('heading', { name: 'Choose a folder' })).toBeVisible();
  await dialog.getByRole('button', { name: /diagrams/ }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
}

test('save wizard blocks the command palette and keeps the original drawing', async ({ page, cloud }) => {
  await open(page); await create(page); await draw(page);
  const originalId = await page.evaluate(async () => (await (window as any).drawchi.listSessions()).data[0].id);
  await page.getByRole('button', { name: 'Save to…' }).click();
  await page.keyboard.press('ControlOrMeta+k');
  await expect(page.getByRole('dialog', { name: 'Where should this drawing live?' })).toBeVisible();
  await expect(page.getByPlaceholder(/search commands/i)).toHaveCount(0);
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
  await expect.poll(() => cloud.puts).toBe(1);
  const uploaded = JSON.parse(Buffer.from([...cloud.files.values()][0].content, 'base64').toString());
  expect(uploaded.elements.filter((element: any) => !element.isDeleted)).toHaveLength(1);
  const sessions = await page.evaluate(async () => (await (window as any).drawchi.listSessions()).data);
  expect(sessions).toHaveLength(1);
  expect(sessions[0].id).toBe(originalId);
  expect(sessions[0].location.provider).toBe('github');
});

test('deleting the wizard target in another tab cancels the save', async ({ page, context, cloud }) => {
  await open(page); await create(page);
  const id = await page.evaluate(async () => (await (window as any).drawchi.listSessions()).data[0].id);
  const other = await context.newPage(); await open(other);
  await page.getByRole('button', { name: 'Save to…' }).click();
  await other.evaluate(async id => { const result = await (window as any).drawchi.deleteSession(id); if (!result.ok) throw new Error(result.error); }, id);
  await expect(page.getByText('This drawing was deleted in another tab. Save was cancelled.')).toBeVisible();
  await expect(page.getByRole('dialog', { name: 'Where should this drawing live?' })).toHaveCount(0);
  expect(cloud.puts).toBe(0);
  expect(await page.evaluate(async () => (await (window as any).drawchi.listSessions()).data)).toHaveLength(0);
  await other.close();
});

test('smoke: opening a session does not enter a render loop', async ({ page, cloud }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', msg => { if (msg.type() === 'error' && /maximum update depth/i.test(msg.text())) errors.push(msg.text()); });
  await open(page); await create(page); await page.waitForTimeout(5000);
  expect(errors).toEqual([]);
});

test('deleting a shape keeps one editor and persists the deletion', async ({ page, cloud }) => {
  const duplicateKeys: string[] = [];
  page.on('console', message => { if (/same key|two children/i.test(message.text())) duplicateKeys.push(message.text()); });
  await open(page); await create(page); await draw(page);
  const liveElements = () => page.evaluate(async () => {
    const api = (window as any).drawchi;
    const session = (await api.listSessions()).data[0];
    return JSON.parse((await api.loadSession(session.id)).data.sceneJSON).elements.filter((element: any) => !element.isDeleted).length;
  });
  await expect.poll(liveElements).toBe(1);
  await page.keyboard.press('Delete');
  await expect(page.locator('.excalidraw canvas.interactive')).toHaveCount(1);
  await expect.poll(liveElements).toBe(0);
  await page.reload();
  await expect(page.locator('.excalidraw canvas.interactive')).toHaveCount(1);
  await expect.poll(liveElements).toBe(0);
  expect(duplicateKeys).toEqual([]);
});

test('drawing templates: save, reuse as independent drawings, rename and remove', async ({ page, cloud }) => {
  await open(page); await create(page); await draw(page);
  await page.evaluate(() => {
    const image = document.createElement('canvas');
    image.width = image.height = 24;
    const ctx = image.getContext('2d')!;
    ctx.fillStyle = 'purple';
    ctx.fillRect(0, 0, 24, 24);
    const bytes = Uint8Array.from(atob(image.toDataURL().split(',')[1]), char => char.charCodeAt(0));
    const clipboardData = new DataTransfer();
    clipboardData.items.add(new File([bytes], 'sample.png', { type: 'image/png' }));
    document.querySelector('canvas.interactive')!.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true }));
  });
  const sessions = () => page.evaluate(async () => (await (window as any).drawchi.listSessions()).data as { id: string; title: string; location: { provider: string } }[]);
  const liveElements = (id: string) => page.evaluate(async (id) => JSON.parse((await (window as any).drawchi.loadSession(id)).data.sceneJSON).elements.filter((element: any) => !element.isDeleted).length, id);
  const files = (id: string) => page.evaluate(async (id) => JSON.parse((await (window as any).drawchi.loadSession(id)).data.sceneJSON).files, id);
  await expect.poll(async () => { const [first] = await sessions(); return first ? liveElements(first.id) : 0; }).toBe(2);
  const [source] = await sessions();
  const sourceFiles = await files(source.id);
  expect(Object.keys(sourceFiles)).toHaveLength(1);
  const dialog = page.getByRole('dialog', { name: 'Start from a template' });

  await page.getByRole('button', { name: 'Drawing templates' }).click();
  await expect(dialog.getByText('No templates yet.')).toBeVisible();
  await page.keyboard.press('ControlOrMeta+k');
  await expect(page.getByRole('dialog', { name: 'Search and commands' })).toHaveCount(0);
  await dialog.getByLabel('Save current drawing as a template').fill('Flow starter');
  await dialog.getByRole('button', { name: 'Save template' }).click();
  await expect(dialog.getByRole('status')).toContainText('Saved “Flow starter”');
  await expect(dialog.getByText('Flow starter', { exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);

  await page.reload();
  await expect(page.getByRole('button', { name: 'New session' })).toBeVisible();
  await page.getByRole('button', { name: 'Drawing templates' }).click();
  await expect(dialog.getByText('Flow starter', { exact: true })).toBeVisible();
  await dialog.getByRole('button', { name: 'Rename Flow starter' }).click();
  await dialog.getByLabel('New name for Flow starter').fill('Flow base');
  await dialog.getByRole('button', { name: 'Save name' }).click();
  await expect(dialog.getByRole('status')).toContainText('Renamed to “Flow base”');
  await expect(dialog.getByText('Flow starter', { exact: true })).toHaveCount(0);

  await page.evaluate(() => {
    const api = (window as any).drawchi;
    api.originalSave = api.saveSession;
    api.saveSession = async () => ({ ok: false, error: 'Could not write this drawing.' });
  });
  try {
    await dialog.getByRole('button', { name: 'Use Flow base' }).click();
    await expect(dialog.getByRole('alert')).toContainText('Could not write this drawing.');
    expect(await sessions()).toHaveLength(1);
  } finally {
    await page.evaluate(() => { const api = (window as any).drawchi; api.saveSession = api.originalSave; delete api.originalSave; });
  }

  await dialog.getByRole('button', { name: 'Use Flow base' }).click();
  await expect(dialog).toHaveCount(0);
  await expect.poll(async () => (await sessions()).length).toBe(2);
  const copy = (await sessions()).find(session => session.id !== source.id)!;
  expect(copy.id).not.toBe(source.id);
  expect(copy.location.provider).toBe('browser');
  await expect.poll(() => liveElements(copy.id)).toBe(2);
  expect(await files(copy.id)).toEqual(sourceFiles);

  // Editing the copy changes neither the template nor the source drawing.
  await page.locator('.excalidraw canvas.interactive').click();
  await draw(page);
  await expect.poll(() => liveElements(copy.id)).toBe(3);
  expect(await liveElements(source.id)).toBe(2);

  await page.getByRole('button', { name: 'Drawing templates' }).click();
  await dialog.getByRole('button', { name: 'Use Flow base' }).click();
  await expect(dialog).toHaveCount(0);
  await expect.poll(async () => (await sessions()).length).toBe(3);
  const second = (await sessions()).find(session => session.id !== source.id && session.id !== copy.id)!;
  expect(second.location.provider).toBe('browser');
  await expect.poll(() => liveElements(second.id)).toBe(2);

  await page.getByRole('button', { name: 'Drawing templates' }).click();
  await dialog.getByRole('button', { name: 'Remove Flow base' }).click();
  await dialog.getByRole('button', { name: 'Confirm remove Flow base' }).click();
  await expect(dialog.getByRole('status')).toContainText('Removed “Flow base”');
  await expect(dialog.getByText('No templates yet.')).toBeVisible();
  await page.reload();
  await page.getByRole('button', { name: 'Drawing templates' }).click();
  await expect(dialog.getByText('No templates yet.')).toBeVisible();
  expect((await sessions()).length).toBe(3);
});

test('opening a template leaves the previous drawing queued for auto-sync', async ({ page, cloud }) => {
  await open(page); await create(page);
  const templatesButton = page.getByRole('button', { name: 'Drawing templates' });
  const templates = page.getByRole('dialog', { name: 'Start from a template' });
  await templatesButton.click();
  await templates.getByLabel('Save current drawing as a template').fill('Starter');
  await templates.getByRole('button', { name: 'Save template' }).click();
  await expect(templates.getByRole('status')).toContainText('Saved “Starter”');
  await templates.getByRole('button', { name: 'Close templates' }).click();
  await github(page);

  await page.evaluate(async () => {
    const result = await (window as any).drawchi.setSettings(JSON.stringify({ autoSync: true, autoSyncDelaySec: 5 }));
    if (!result.ok) throw new Error(result.error);
  });
  await page.reload();
  const status = page.getByRole('group', { name: 'Drawing save status' });
  await expect(status).toContainText('Saved to GitHub');
  const puts = cloud.puts;
  await page.locator('.excalidraw canvas.interactive').click();
  await draw(page);
  await expect(status).toContainText('Changes not synced to GitHub');
  await templatesButton.click();
  expect(cloud.puts).toBe(puts);
  await templates.getByRole('button', { name: 'Use Starter' }).click();
  await expect(page.getByRole('button', { name: 'Rename Starter' })).toBeVisible();
  // The original must still be unsynced after the switch. A PUT while it was
  // active would exercise the regular editor timer rather than the queue.
  expect(cloud.puts).toBe(puts);

  await expect.poll(() => cloud.puts, { timeout: 10_000 }).toBe(puts + 1);
  await expect(page.getByRole('button', { name: 'Rename Starter' })).toBeVisible();
  const [remote] = [...cloud.files.values()];
  const scene = JSON.parse(Buffer.from(remote.content, 'base64').toString());
  expect(scene.elements.filter((element: { isDeleted?: boolean }) => !element.isDeleted)).toHaveLength(1);
});

test('sessions: rename, add and filter tags, and persist on reload', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Rename Untitled drawing' }).click();
  await page.getByLabel('Session title').fill('Roadmap'); await page.getByLabel('Session title').press('Enter');
  await page.getByRole('button', { name: 'Add tags' }).click();
  await page.getByLabel('Add a tag').fill('Planning'); await page.getByLabel('Add a tag').press('Enter');
  await page.getByRole('button', { name: 'Close tag editor' }).click();
  await page.getByRole('button', { name: 'New session' }).click();
  await expect(page.getByRole('button', { name: 'Rename Untitled drawing' })).toBeVisible();
  const filter = page.getByLabel('Filter sessions by tag');
  await filter.getByRole('button', { name: /Planning/ }).click();
  await expect(filter.getByRole('button', { name: /Planning/ })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('button', { name: /Untitled drawing.*Local only/ })).toHaveCount(0);
  await page.getByRole('button', { name: /Roadmap.*Local only/ }).click();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Rename Roadmap' })).toBeVisible();
  await expect(page.getByLabel('Filter sessions by tag').getByRole('button', { name: /Planning/ })).toHaveAttribute('aria-pressed', 'true');
});

test('pinned drawings: pin via Actions, persist, rank in search, filter by tag and unpin', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Rename Untitled drawing' }).click();
  await page.getByLabel('Session title').fill('Alpha plan'); await page.getByLabel('Session title').press('Enter');
  await page.getByRole('button', { name: 'Add tags' }).click();
  await page.getByLabel('Add a tag').fill('Work'); await page.getByLabel('Add a tag').press('Enter');
  await page.getByRole('button', { name: 'Close tag editor' }).click();
  await page.getByRole('button', { name: 'New session' }).click();
  await expect(page.getByRole('button', { name: 'Rename Untitled drawing' })).toBeVisible();
  await page.getByRole('button', { name: 'Rename Untitled drawing' }).click();
  await page.getByLabel('Session title').fill('Alpha notes'); await page.getByLabel('Session title').press('Enter');
  const pinned = page.getByRole('region', { name: 'Pinned drawings' });
  const rows = page.locator('.sessions-list .session-item');
  await expect(rows).toHaveCount(2);
  await expect(pinned).toHaveCount(0);
  await page.getByRole('button', { name: 'Actions for Alpha plan' }).click();
  await page.getByRole('button', { name: 'Pin drawing' }).click();
  await expect(pinned.getByText('Alpha plan')).toBeVisible();
  await expect(page.getByText('Alpha plan')).toHaveCount(1);
  await expect(rows.first()).toContainText('Alpha plan');
  await expect(page.getByRole('button', { name: 'Actions for Alpha plan' })).toBeFocused();
  await page.reload();
  await expect(page.getByRole('region', { name: 'Pinned drawings' }).getByText('Alpha plan')).toBeVisible();
  await expect(rows.first()).toContainText('Alpha plan');
  await page.keyboard.press('ControlOrMeta+k');
  const palette = page.getByRole('dialog', { name: 'Search and commands' });
  await expect(palette.locator('.palette-results button').first()).toContainText('Alpha plan');
  await palette.getByLabel('Search drawings and commands').fill('Alpha');
  await expect(palette.getByRole('button').filter({ hasText: /Alpha/ })).toHaveCount(2);
  await expect(palette.getByRole('button').filter({ hasText: /Alpha/ }).first()).toContainText('Alpha plan');
  await page.keyboard.press('Escape');
  const filter = page.getByLabel('Filter sessions by tag');
  await filter.getByRole('button', { name: /Work/ }).click();
  await expect(rows).toHaveCount(1);
  await page.getByRole('button', { name: 'Actions for Alpha plan' }).click();
  await page.getByRole('button', { name: 'Unpin drawing' }).click();
  await expect(page.getByRole('region', { name: 'Pinned drawings' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Actions for Alpha plan' })).toBeFocused();
});

test('a stale session list does not remove a newly pinned drawing', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Rename Untitled drawing' }).click();
  const title = page.getByLabel('Session title');
  await title.fill('Earlier drawing'); await title.press('Enter');
  await expect(page.getByRole('button', { name: 'Rename Earlier drawing' })).toBeVisible();

  await page.evaluate(() => {
    const app = window as typeof window & { releaseStaleSessions?: () => void };
    const api = (window as any).drawchi;
    const list = api.listSessions;
    api.listSessions = async () => {
      api.listSessions = list;
      const snapshot = await list();
      await new Promise<void>(resolve => { app.releaseStaleSessions = resolve; });
      return snapshot;
    };
    window.dispatchEvent(new StorageEvent('storage', { key: 'goexcali_sessions_index' }));
  });
  await page.waitForFunction(() => (window as typeof window & { releaseStaleSessions?: () => void }).releaseStaleSessions !== undefined);

  await create(page);
  await page.getByRole('button', { name: 'Actions for Untitled drawing' }).click();
  await page.getByRole('button', { name: 'Pin drawing' }).click();
  const pinned = page.getByRole('region', { name: 'Pinned drawings' });
  await expect(pinned.getByText('Untitled drawing')).toBeVisible();
  await page.evaluate(async () => {
    (window as typeof window & { releaseStaleSessions?: () => void }).releaseStaleSessions?.();
    await new Promise(requestAnimationFrame);
  });

  await page.reload();
  await expect(pinned.getByText('Untitled drawing')).toBeVisible();
});

test('GitHub wizard saves a new drawing', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page);
  expect(cloud.puts).toBe(1); expect(cloud.files.size).toBe(1);
});

test('location and export menus close with Escape and return focus', async ({ page, cloud }) => {
  await open(page); await create(page);
  const location = page.locator('.location-chip');
  await location.click();
  await expect(page.locator('#location-menu')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('#location-menu')).toHaveCount(0);
  await expect(location).toBeFocused();
  await location.click();
  await page.getByRole('button', { name: 'Change location…' }).click();
  await expect(page.getByRole('dialog', { name: 'Where should this drawing live?' })).toBeVisible();
  await page.getByRole('button', { name: 'Close wizard' }).click();
  const exportButton = page.getByRole('button', { name: 'Export', exact: true });
  await exportButton.click();
  await expect(page.locator('#export-menu')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('#export-menu')).toHaveCount(0);
  await expect(exportButton).toBeFocused();
});

test('storage dropdowns remain usable and persist their settings', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  const settings = page.getByRole('dialog', { name: 'Storage' });
  const delay = settings.getByRole('combobox', { name: /Sync after/ });
  const automaticSync = settings.getByRole('checkbox', { name: /Sync automatically/ });
  await expect(automaticSync).not.toBeChecked();
  await expect(delay).toHaveCount(0);
  await expect(settings.getByText('Sync after')).toHaveCount(0);
  await automaticSync.check();
  await expect(delay).toBeVisible();
  await delay.selectOption('60');
  await automaticSync.uncheck();
  await expect(delay).toHaveCount(0);
  await expect(settings.getByText('Sync after')).toHaveCount(0);
  await automaticSync.check();
  await expect(delay).toHaveValue('60');
  await settings.getByRole('combobox', { name: /Save a preview image/ }).selectOption('svg');
  await settings.getByRole('combobox', { name: /Theme/ }).selectOption('dark');
  await settings.getByRole('combobox', { name: /Restore mode/ }).selectOption('replace');
  await expect(settings.getByRole('combobox', { name: /Restore mode/ })).toHaveValue('replace');
  await settings.getByRole('button', { name: 'Close settings' }).click();
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  await expect(settings.getByRole('combobox', { name: /Sync after/ })).toHaveValue('60');
  await expect(settings.getByRole('combobox', { name: /Save a preview image/ })).toHaveValue('svg');
  await expect(settings.getByRole('combobox', { name: /Theme/ })).toHaveValue('dark');
});

test('share: local export and copied GitHub link', async ({ page, context, cloud }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await open(page);
  await expect(page.getByRole('button', { name: 'Share', exact: true })).toHaveCount(0);
  await create(page);
  const trigger = page.getByRole('button', { name: 'Share', exact: true });
  await trigger.click();
  const menu = page.locator('#share-menu');
  await expect(menu.getByRole('button', { name: 'Copy read-only link' })).toBeVisible();
  await expect(menu.getByRole('button', { name: 'Export .excalidraw' })).toBeVisible();
  await expect(menu.getByRole('button', { name: 'Copy file link' })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(menu).toHaveCount(0);
  await expect(trigger).toBeFocused();

  await github(page);
  await trigger.click();
  await expect(menu.getByRole('button', { name: 'Export .excalidraw' })).toBeVisible();
  await menu.getByRole('button', { name: 'Copy file link' }).click();
  await expect(menu.getByRole('button', { name: 'File link copied' })).toBeVisible();
  const expected = await page.evaluate(async () => { const api = (window as any).drawchi; return (await api.listSessions()).data[0].location.webUrl; });
  expect(expected).toMatch(/^https:\/\/github\.com\/alice\/drawings\/blob\/main\//);
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(expected);
  await page.keyboard.press('Escape');
  await expect(menu).toHaveCount(0);
  await expect(trigger).toBeFocused();
  await page.evaluate(() => Object.defineProperty(navigator.clipboard, 'writeText', { configurable: true, value: () => Promise.reject(new Error('clipboard unavailable')) }));
  await trigger.click();
  await menu.getByRole('button', { name: 'Copy file link' }).click();
  const fallback = menu.getByLabel('Drawing link');
  await expect(fallback).toHaveValue(expected);
  await expect(fallback).toBeFocused();
  await page.mouse.click(5, 5);
  await expect(menu).toHaveCount(0);
  expect(cloud.files.size).toBe(1);
});

test('missing storage account can be moved to this browser', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.evaluate(async () => {
    const api = (window as any).drawchi;
    const session = (await api.listSessions()).data[0];
    const result = await api.setLocation(session.id, JSON.stringify({ provider: 'github', accountId: 'missing-account', owner: 'alice', repo: 'drawings', branch: 'main', path: 'diagrams/missing.excalidraw' }));
    if (!result.ok) throw new Error(result.error);
  });
  await page.reload();
  await page.getByRole('button', { name: 'Fix storage…' }).click();
  const dialog = page.getByRole('dialog', { name: 'Fix storage' });
  await dialog.getByRole('button', { name: /Keep it in this browser only/ }).click();
  await expect(page.locator('header').getByRole('button', { name: /This browser/ })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Save to…' })).toBeVisible();
  await expect(page.locator('.toast-error')).toHaveCount(0);
  expect(cloud.puts).toBe(0);
});

test('conflict: keep both preserves local copy and loads remote', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page);
  const path = [...cloud.files.keys()][0];
  const remote = JSON.stringify({ type: 'excalidraw', version: 2, source: 'remote-test', elements: [], appState: {}, files: {} });
  cloud.changeRemote(path, remote);
  await draw(page);
  await page.getByRole('button', { name: 'Sync', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Two versions of this drawing' });
  await expect(dialog).toBeVisible(); await dialog.getByRole('button', { name: /Keep both/ }).click();
  await expect(page.getByRole('button', { name: /Untitled drawing \(my copy\)/ }).first()).toBeVisible();
  const sessions = await page.evaluate(async () => { const api = (window as any).drawchi; const list = await api.listSessions(); return Promise.all(list.data.map((s: any) => api.loadSession(s.id))); });
  const original = sessions.find((s: any) => s.data.title === 'Untitled drawing').data;
  expect(JSON.parse(original.sceneJSON).source).toBe('remote-test');
  expect(JSON.parse(original.sceneJSON).elements).toEqual(JSON.parse(remote).elements);
});

test('migration: revoked legacy token shows inline reconnect without toast', async ({ page, cloud }) => {
  await page.addInitScript(() => {
    localStorage.setItem('goexcali_github_config', JSON.stringify({ token: 'old-token', owner: 'alice', repo: 'drawings', branch: 'main', directory: 'diagrams' }));
    localStorage.setItem('goexcali_sessions_index', JSON.stringify([{ id: 'legacy', title: 'Old', githubPath: 'diagrams/a.excalidraw', githubSha: 'sha', syncStatus: 'synced' }]));
  });
  await open(page);
  await expect(page.getByRole('button', { name: 'Reconnect', exact: true }).first()).toBeVisible();
  expect(cloud.rejected).toBeGreaterThan(0);
  await expect(page.locator('.toast')).toHaveCount(0);
  const state = await page.evaluate(() => ({ old: localStorage.getItem('goexcali_github_config'), accounts: localStorage.getItem('goexcali_accounts'), index: localStorage.getItem('goexcali_sessions_index') }));
  expect(state.old).toBeNull(); expect(state.accounts).toContain('github'); expect(state.index).toContain('diagrams/a.excalidraw'); expect(state.index).toContain('accountId');
});

test('history: restore an older revision as modified', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page);
  await draw(page); await page.getByRole('button', { name: 'Sync', exact: true }).click();
  await expect.poll(() => cloud.commits.length).toBe(2);
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
  await page.getByRole('button', { name: 'History' }).click();
  const dialog = page.getByRole('dialog', { name: 'Version history' });
  const rows = dialog.locator('.revision-row'); await expect(rows).toHaveCount(2);
  await rows.nth(1).getByRole('button').click();
  await dialog.getByRole('button', { name: /Restore/ }).click();
  await expect(page.locator('header').getByText('Modified')).toBeVisible();
});

test('history: compare an older revision with the current drawing without writing or restoring', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page);
  await page.locator('.excalidraw canvas.interactive').click();
  await draw(page); await page.getByRole('button', { name: 'Sync', exact: true }).click();
  await expect.poll(() => cloud.commits.length).toBe(2);
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
  await page.locator('.excalidraw canvas.interactive').click();
  // Delete the saved rectangle only in the current drawing.
  await page.keyboard.press('ControlOrMeta+a');
  await page.keyboard.press('Delete');
  await expect(page.locator('header').getByText('Modified')).toBeVisible();
  await expect(page.getByRole('group', { name: 'Drawing save status' })).toContainText('Saved on this device');
  const currentScene = () => page.evaluate(async () => {
    const api = (window as any).drawchi;
    const id = localStorage.getItem('goexcali_active_session');
    return (await api.loadSession(id)).data.sceneJSON;
  });
  const original = await currentScene();
  await page.getByRole('button', { name: 'History' }).click();
  const dialog = page.getByRole('dialog', { name: 'Version history' });
  await expect(dialog.locator('.revision-row')).toHaveCount(2);
  const revision = dialog.locator('.revision-row').first();
  await revision.getByRole('button').click();
  await expect(dialog.locator('.revision-canvas')).toHaveCount(1);
  const puts = cloud.puts; const commits = cloud.commits.length;
  const toggle = dialog.getByRole('button', { name: 'Compare with current drawing' });
  await expect(toggle).toHaveAttribute('aria-pressed', 'false');
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-pressed', 'true');
  await expect(dialog.locator('.revision-canvas')).toHaveCount(2);
  const current = dialog.getByRole('region', { name: 'Current drawing' });
  await expect(current).toBeVisible();
  const saved = dialog.getByRole('region', { name: 'Saved revision' });
  await expect(saved).toBeVisible();
  await expect(saved.locator('.revision-pane-meta')).not.toHaveText('');
  const hasInk = (pane: typeof current) => pane.locator('canvas.static').evaluate((canvas: HTMLCanvasElement) => {
    const pixels = canvas.getContext('2d')!.getImageData(0, 0, canvas.width, canvas.height).data;
    for (let i = 0; i < pixels.length; i += 4) {
      if (pixels[i + 3] > 0 && pixels[i] < 100 && pixels[i + 1] < 100 && pixels[i + 2] < 100) return true;
    }
    return false;
  });
  await expect.poll(() => hasInk(saved)).toBe(true);
  await expect.poll(() => hasInk(current)).toBe(false);
  await expect(revision).toHaveClass(/selected/);
  await expect(dialog.getByRole('button', { name: 'Restore this version' })).toBeEnabled();
  await page.setViewportSize({ width: 390, height: 800 });
  const paneToggle = dialog.getByRole('group', { name: 'Choose which drawing to show' });
  await paneToggle.getByRole('button', { name: 'Current drawing' }).click();
  await expect(dialog.getByRole('region', { name: 'Current drawing' })).toBeVisible();
  await expect(saved).toBeHidden();
  await expect(revision).toHaveClass(/selected/);
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-pressed', 'false');
  await expect(dialog.locator('.revision-canvas')).toHaveCount(1);
  await dialog.getByRole('button', { name: 'Close history' }).click();
  expect(await currentScene()).toBe(original);
  expect(cloud.puts).toBe(puts); expect(cloud.commits.length).toBe(commits);
  await expect(page.locator('header .status')).toHaveText('Modified');
});

async function openDriveAccountStep(page: Page) {
  await page.getByRole('button', { name: 'Save to…' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('button', { name: /^Google Drive/ }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await expect(dialog.getByRole('heading', { name: 'Connect to Google Drive' })).toBeVisible();
  return dialog;
}

test('Drive wizard saves to a folder picked from My Drive', async ({ page, cloud }) => {
  await open(page); await create(page);
  const dialog = await openDriveAccountStep(page);
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  await dialog.getByRole('button', { name: 'Diagrams', exact: true }).click();
  await dialog.getByRole('button', { name: 'Select folder' }).click();
  await expect(dialog.locator('.folder-preview')).toContainText('Diagrams');
  await dialog.getByRole('button', { name: 'Next' }).click();
  await expect(dialog.getByLabel('File name')).toHaveValue('untitled-drawing');
  await expect(dialog.getByText('STEP 4 OF 4')).toBeVisible();
  await expect(dialog.getByLabel('Encrypt this drawing')).toBeVisible();
  await dialog.getByLabel('File name').fill('Final drawing.EXCALIDRAW');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
  expect([...cloud.drive.values()][0].parents).toEqual(['folder1']);
  expect([...cloud.drive.values()][0].name).toBe('Final drawing.excalidraw');
});

test('Drive wizard saves an encrypted drawing from the name step', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  const settings = page.getByRole('dialog', { name: 'Storage' });
  await settings.getByRole('button', { name: 'Enable', exact: true }).click();
  await settings.getByLabel('New passphrase').fill('correct horse battery staple');
  await settings.getByLabel('Confirm passphrase').fill('correct horse battery staple');
  await settings.getByLabel("I understand a forgotten passphrase can't be recovered").check();
  await settings.getByRole('button', { name: 'Enable encryption' }).click();
  await expect(settings.getByText('Enabled · Unlocked')).toBeVisible({ timeout: 15000 });
  await settings.getByRole('button', { name: 'Close settings' }).click();
  const dialog = await openDriveAccountStep(page);
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByLabel('File name').fill('private');
  await dialog.getByLabel('Encrypt this drawing').check();
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible({ timeout: 20000 });
  const saved = [...cloud.drive.values()][0];
  expect(saved.name).toBe('private.excalidraw.enc');
  expect(JSON.parse(saved.content).type).toBe('drawvault-encrypted');
});

test('Drive wizard offers encryption setup before enabling encryption', async ({ page, cloud }) => {
  await open(page); await create(page);
  const wizard = await openDriveAccountStep(page);
  await wizard.getByRole('button', { name: 'Continue with Google' }).click();
  await wizard.getByRole('button', { name: 'Next' }).click();
  await wizard.getByRole('button', { name: 'Next' }).click();
  await wizard.getByLabel('File name').fill('Protected drawing');
  await expect(wizard.getByLabel('Encrypt this drawing')).toBeDisabled();
  await wizard.getByRole('button', { name: 'Set up encryption' }).click();
  const settings = page.getByRole('dialog', { name: 'Storage' });
  await settings.getByRole('button', { name: 'Enable', exact: true }).click();
  await settings.getByLabel('New passphrase').fill('correct horse battery staple');
  await settings.getByLabel('Confirm passphrase').fill('correct horse battery staple');
  await settings.getByLabel("I understand a forgotten passphrase can't be recovered").check();
  await settings.getByRole('button', { name: 'Enable encryption' }).click();
  await expect(settings.getByText('Enabled · Unlocked')).toBeVisible({ timeout: 15000 });
  await settings.getByRole('button', { name: 'Close settings' }).click();
  await expect(wizard.getByLabel('File name')).toHaveValue('Protected drawing');
  await expect(wizard.getByLabel('Encrypt this drawing')).toBeEnabled();
  await wizard.getByLabel('Encrypt this drawing').check();
  await wizard.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible({ timeout: 20000 });
  expect([...cloud.drive.values()][0].name).toBe('Protected drawing.excalidraw.enc');
});

test('Drive wizard saves at My Drive top level after selecting another folder', async ({ page, cloud }) => {
  await open(page); await create(page);
  const dialog = await openDriveAccountStep(page);
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await expect(dialog.locator('.folder-preview')).toHaveText('My Drive');
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  await dialog.getByRole('button', { name: 'Diagrams', exact: true }).click();
  await dialog.getByRole('button', { name: 'Select folder' }).click();
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(dialog.locator('.folder-preview')).toContainText('Diagrams');
  await dialog.locator('.folder-preview').getByRole('button', { name: 'My Drive' }).click();
  await expect(dialog.locator('.folder-preview')).toHaveText('My Drive');
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
  expect([...cloud.drive.values()][0].parents).toEqual(['root']);
});

test('storage settings show reconnect only when a Drive account needs authentication', async ({ page, cloud }) => {
  await open(page); await create(page);
  const wizard = await openDriveAccountStep(page);
  await wizard.getByRole('button', { name: 'Continue with Google' }).click();
  await expect(wizard.getByText('Connected', { exact: true })).toBeVisible();
  await wizard.getByRole('button', { name: 'Close wizard' }).click();
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  let settings = page.getByRole('dialog', { name: 'Storage' });
  let account = settings.locator('.account-row').filter({ hasText: 'alice@example.test' });
  await expect(account.getByText('Connected', { exact: true })).toBeVisible();
  await expect(account.getByRole('button', { name: 'Reconnect', exact: true })).toHaveCount(0);
  await expect(account.getByRole('button', { name: 'Disconnect Alice' })).toBeVisible();
  await page.reload();
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  settings = page.getByRole('dialog', { name: 'Storage' });
  account = settings.locator('.account-row').filter({ hasText: 'alice@example.test' });
  await expect(account.getByText('Sign in again')).toBeVisible();
  await expect(account.getByRole('button', { name: 'Reconnect', exact: true })).toBeEnabled();
  await account.getByRole('button', { name: 'Reconnect', exact: true }).click();
  await expect(account.getByText('Connected', { exact: true })).toBeVisible();
  await expect(account.getByRole('button', { name: 'Reconnect', exact: true })).toHaveCount(0);
});

test('Drive wizard reconnects a saved account directly from the account step', async ({ page, cloud }) => {
  await open(page); await create(page);
  const firstVisit = await openDriveAccountStep(page);
  await firstVisit.getByRole('button', { name: 'Continue with Google' }).click();
  await expect(firstVisit.getByText('Connected', { exact: true })).toBeVisible();
  await expect(firstVisit.getByRole('button', { name: 'Connect another Google account' })).toBeEnabled();
  await page.reload();

  const dialog = await openDriveAccountStep(page);
  const reconnect = dialog.getByRole('button', { name: 'Reconnect Alice', exact: true });
  await expect(reconnect).toBeEnabled();
  await expect(dialog.getByRole('button', { name: 'Next', exact: true })).toBeDisabled();
  await page.evaluate(() => { (window as any).cancelGoogleSignIn = true; });
  await reconnect.click();
  await expect(dialog.getByText('Google sign-in was cancelled or blocked.')).toBeVisible();
  await reconnect.click();

  await expect(dialog.getByRole('heading', { name: 'Choose a folder' })).toBeVisible();
  await expect(dialog.getByRole('button', { name: /Disconnect/ })).toHaveCount(0);
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  await expect(dialog.getByRole('button', { name: 'Diagrams', exact: true })).toBeVisible();
});

test('Drive wizard does not connect without Drive file permission', async ({ page, cloud }) => {
  await open(page); await create(page);
  const dialog = await openDriveAccountStep(page);
  await page.evaluate(() => { (window as any).googleScope = 'https://www.googleapis.com/auth/drive'; });
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await expect(dialog.getByText('Google Drive access was not granted.')).toBeVisible();
  await expect(dialog.getByRole('button', { name: 'Next', exact: true })).toBeDisabled();
});

test('Drive wizard reconnects and returns to the folder explorer after token expiry', async ({ page, cloud }) => {
  await open(page); await create(page);
  const dialog = await openDriveAccountStep(page);
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  cloud.rejectNextDriveFolderList = true;
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  const feedback = dialog.locator('.wizard-reconnect-feedback');
  await expect(feedback.getByText('Your Google Drive connection needs to be renewed.')).toBeVisible();
  await page.evaluate(() => { (window as any).cancelGoogleSignIn = true; });
  await feedback.getByRole('button', { name: 'Reconnect Google' }).click();
  await expect(feedback.getByText('Google sign-in was cancelled or blocked.')).toBeVisible();
  await feedback.getByRole('button', { name: 'Reconnect Google' }).click();
  await expect(dialog.getByRole('button', { name: 'Diagrams', exact: true })).toBeVisible();
  await expect(feedback).toHaveCount(0);
});

test('Drive wizard disconnects immediately and keeps linked drawings', async ({ page, cloud }) => {
  await open(page); await create(page);
  const firstVisit = await openDriveAccountStep(page);
  await firstVisit.getByRole('button', { name: 'Continue with Google' }).click();
  for (let i = 0; i < 2; i++) await firstVisit.getByRole('button', { name: 'Next' }).click();
  await firstVisit.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
  const file = [...cloud.drive.values()][0];
  await create(page);

  const dialog = await openDriveAccountStep(page);
  const disconnect = dialog.getByRole('button', { name: 'Disconnect Alice', exact: true });
  const prompts: string[] = [];
  page.on('dialog', prompt => { prompts.push(prompt.message()); void prompt.dismiss(); });
  await disconnect.click();
  await expect(disconnect).toHaveCount(0);
  expect(prompts).toEqual([]);
  await expect(dialog.getByRole('button', { name: 'Continue with Google' })).toBeEnabled();
  await expect(dialog.getByRole('button', { name: 'Next', exact: true })).toBeDisabled();
  expect(cloud.drive.get(file.id)).toEqual(file);

  await page.reload();
  const afterReload = await openDriveAccountStep(page);
  await expect(afterReload.getByRole('button', { name: 'Disconnect Alice' })).toHaveCount(0);
  await afterReload.getByRole('button', { name: 'Close wizard' }).click();
  await expect(page.locator('.session-item')).toHaveCount(2);
});

test('offline shows status and disables pull', async ({ page, context, cloud }) => {
  await open(page); await create(page); await github(page);
  await context.setOffline(true);
  await expect(page.getByText('Offline', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Pull latest' })).toBeDisabled();
});

test('header offers a local retry without syncing to GitHub', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page);
  const header = page.locator('header');
  const status = header.getByRole('group', { name: 'Drawing save status' });
  await expect(status).toContainText('Saved on this device');
  await expect(status).toContainText('Saved to GitHub');
  const puts = cloud.puts;
  await page.evaluate(() => { const api = (window as any).drawchi; (window as any).__saveSession = api.saveSession; api.saveSession = async () => ({ ok: false, error: 'Disk full' }); });
  try {
    await page.locator('.excalidraw canvas.interactive').click();
    await draw(page);
    await expect(status).toContainText('Could not save on this device');
    await expect(status).not.toContainText('Saved on this device');
    await expect(status).not.toContainText('Saved to GitHub');
    await expect(header.getByText('Modified', { exact: true })).toBeVisible();
    await expect(header.getByText('Synced', { exact: true })).toHaveCount(0);
  } finally {
    await page.evaluate(() => { (window as any).drawchi.saveSession = (window as any).__saveSession; delete (window as any).__saveSession; });
  }
  await header.getByRole('button', { name: 'Retry saving on this device' }).click();
  await expect(status).toContainText('Saved on this device');
  await expect(status).toContainText('Changes not synced to GitHub');
  await expect(header.getByRole('button', { name: 'Retry saving on this device' })).toHaveCount(0);
  expect(cloud.puts).toBe(puts);
});

test('a failed GitHub sync is labelled separately and can be retried', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Rename Untitled drawing' }).click();
  const title = page.getByLabel('Session title');
  await title.fill('Remote drawing');
  await title.press('Enter');
  await github(page);
  const header = page.locator('header');
  const status = header.getByRole('group', { name: 'Drawing save status' });
  await page.locator('.excalidraw canvas.interactive').click();
  await draw(page);
  await expect(status).toContainText('Saved on this device');
  await expect(status).toContainText('Changes not synced to GitHub');
  let failing = true;
  await page.route('https://api.github.com/**/contents/**', route => {
    if (!failing || route.request().method() !== 'PUT') return route.fallback();
    return route.fulfill({ status: 500, headers: { 'access-control-allow-origin': '*' }, contentType: 'application/json', body: JSON.stringify({ message: 'Server error' }) });
  });
  await header.getByRole('button', { name: 'Sync', exact: true }).click();
  await expect(status).toContainText('GitHub sync failed');
  await expect(status).toContainText('Saved on this device');
  await expect(header.getByRole('button', { name: 'Retry sync' })).toBeVisible();

  await create(page);
  await expect(status).toHaveText('Saved on this device');
  await page.getByRole('button', { name: /Remote drawing.*Modified/ }).click();
  await expect(status).toContainText('GitHub sync failed');

  failing = false;
  await header.getByRole('button', { name: 'Retry sync' }).click();
  await expect(status).toContainText('Saved to GitHub');
  await expect(header.getByText('Synced', { exact: true })).toBeVisible();
  await expect(header.getByRole('button', { name: 'Sync', exact: true })).toBeVisible();
});

test('pulling a current GitHub version clears an earlier push failure', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page);
  const header = page.locator('header');
  const status = header.getByRole('group', { name: 'Drawing save status' });
  await page.locator('.excalidraw canvas.interactive').click();
  await draw(page);
  await expect(status).toContainText('Changes not synced to GitHub');
  await page.route('https://api.github.com/**/contents/**', route => {
    if (route.request().method() !== 'PUT') return route.fallback();
    return route.fulfill({ status: 500, headers: { 'access-control-allow-origin': '*' }, json: { message: 'Server error' } });
  });
  await header.getByRole('button', { name: 'Sync', exact: true }).click();
  await expect(status).toContainText('GitHub sync failed');
  await header.getByRole('button', { name: 'Pull latest' }).click();
  await page.getByRole('dialog', { name: 'Replace your unsynced changes?' }).getByRole('button', { name: 'Keep a copy and replace' }).click();
  await expect(status).toContainText('Saved to GitHub');
  await expect(header.getByRole('button', { name: 'Sync', exact: true })).toBeVisible();
});

test('going offline with unsynced edits pauses GitHub sync without hiding the local save', async ({ page, context, cloud }) => {
  await open(page); await create(page); await github(page);
  const status = page.locator('header').getByRole('group', { name: 'Drawing save status' });
  await context.setOffline(true);
  await expect(page.getByText('Offline', { exact: true })).toBeVisible();
  await page.locator('.excalidraw canvas.interactive').click();
  await draw(page);
  await expect(status).toContainText('Saved on this device');
  await expect(status).toContainText('GitHub sync paused');
  await context.setOffline(false);
  await expect(page.getByText('Offline', { exact: true })).toHaveCount(0);
  await expect(status).toContainText('Changes not synced to GitHub');
});

test('export downloads an SVG', async ({ page, cloud }) => {
  await open(page); await create(page); await draw(page);
  await page.getByRole('button', { name: 'Export', exact: true }).click();
  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Download SVG' }).click();
  expect((await download).suggestedFilename()).toMatch(/\.svg$/);
});

test('shape library import persists across sessions and reload', async ({ page, cloud }) => {
  await open(page); await create(page);
  const item = { id: 'test-library-item', status: 'published', created: Date.now(), name: 'Test shapes', elements: [{ id: 'shape1', type: 'rectangle', x: 0, y: 0, width: 100, height: 60, angle: 0, strokeColor: '#000000', backgroundColor: 'transparent', fillStyle: 'solid', strokeWidth: 1, strokeStyle: 'solid', roughness: 1, opacity: 100, groupIds: [], frameId: null, roundness: null, seed: 1, version: 1, versionNonce: 1, isDeleted: false, boundElements: null, updated: 1, link: null, locked: false }] };
  await page.route('https://libraries.excalidraw.com/test.excalidrawlib', route => route.fulfill({ status: 200, headers: { 'access-control-allow-origin': '*' }, contentType: 'application/json', body: JSON.stringify({ type: 'excalidrawlib', version: 2, source: 'test', libraryItems: [item] }) }));
  let confirmations = 0;
  page.on('dialog', dialog => { confirmations++; void dialog.accept(); });
  await page.evaluate(() => { window.location.hash = `addLibrary=${encodeURIComponent('https://libraries.excalidraw.com/test.excalidrawlib')}&token=x`; });
  await expect.poll(async () => page.evaluate(async () => JSON.parse((await (window as any).drawchi.getLibrary()).data).length)).toBe(1);
  await expect.poll(() => page.evaluate(() => location.hash)).toBe('');
  await page.getByRole('button', { name: 'New session' }).click();
  await page.reload(); await expect(page.getByRole('button', { name: 'New session' })).toBeVisible();
  await expect.poll(async () => page.evaluate(async () => JSON.parse((await (window as any).drawchi.getLibrary()).data).length)).toBe(1);
  await page.getByRole('checkbox', { name: 'Library', exact: true }).check({ force: true });
  await expect(page.getByText('Excalidraw Library', { exact: true })).toBeVisible();
  expect(confirmations).toBe(1);
  const browse = new URL(await page.getByRole('link', { name: 'Browse libraries' }).getAttribute('href') || '');
  expect(browse.searchParams.get('referrer')).toBe(new URL('/', page.url()).href);
  const token = browse.searchParams.get('token'); expect(token).toBeTruthy();
  const before = confirmations;
  await page.evaluate(({ token }) => { window.location.hash = `addLibrary=${encodeURIComponent('https://libraries.excalidraw.com/test.excalidrawlib')}&token=${token}`; }, { token });
  await expect.poll(() => page.evaluate(() => location.hash)).toBe('');
  expect(confirmations).toBe(before);
});

test('backup ZIP contains backup.json and merge restore adds a session', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  const settings = page.getByRole('dialog', { name: 'Storage' });
  const download = page.waitForEvent('download'); await settings.getByRole('button', { name: 'Back up everything' }).click();
  const saved = await download; const path = await saved.path(); expect(path).toBeTruthy();
  expect(execFileSync('unzip', ['-l', path!], { encoding: 'utf8' })).toContain('backup.json');
  const backup = JSON.parse(execFileSync('unzip', ['-p', path!, 'backup.json'], { encoding: 'utf8' }));
  backup.sessions[0].meta.id = 'imported-session'; backup.sessions[0].meta.title = 'Restored drawing';
  await settings.getByLabel('Restore from backup…').setInputFiles({ name: 'backup.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(backup)) });
  await settings.getByRole('button', { name: 'Review backup' }).click();
  await settings.getByRole('button', { name: 'Confirm restore' }).click();
  await expect(settings.getByText(/Restore complete: 1 added/)).toBeVisible();
  await settings.getByRole('button', { name: 'Close settings' }).click();
  await expect(page.getByRole('button', { name: /Restored drawing/ }).first()).toBeVisible();
});

test('backup replace rejects missing sessions and reviews an empty backup', async ({ page, cloud }) => {
  await open(page); await create(page);
  const backup = await page.evaluate(async () => (await (window as any).drawchi.exportBackup(false)).data);
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  const settings = page.getByRole('dialog', { name: 'Storage' });
  await settings.getByRole('combobox', { name: /Restore mode/ }).selectOption('replace');
  const { sessions, ...missing } = backup;
  await settings.getByLabel('Restore from backup…').setInputFiles({ name: 'backup.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(missing)) });
  await settings.getByRole('button', { name: 'Review backup' }).click();
  await expect(settings.getByRole('alert')).toContainText('sessions must be an array');
  await expect.poll(async () => page.evaluate(async () => (await (window as any).drawchi.listSessions()).data.length)).toBe(1);
  backup.sessions = [];
  await settings.getByLabel('Restore from backup…').setInputFiles({ name: 'backup.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(backup)) });
  await settings.getByRole('button', { name: 'Review backup' }).click();
  await expect(settings.getByText('This will delete 1 local drawing. This cannot be undone.')).toBeVisible();
  await settings.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect.poll(async () => page.evaluate(async () => (await (window as any).drawchi.listSessions()).data.length)).toBe(1);
  await settings.getByRole('button', { name: 'Review backup' }).click();
  await settings.getByRole('button', { name: 'Confirm restore' }).click();
  await expect.poll(async () => page.evaluate(async () => (await (window as any).drawchi.listSessions()).data.length)).toBe(0);
});

test('command palette finds text inside a drawing', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.evaluate(async () => { const api = (window as any).drawchi; const meta = (await api.listSessions()).data[0]; const session = (await api.loadSession(meta.id)).data; const scene = JSON.parse(session.sceneJSON); scene.elements = [{ id: 'text-search', type: 'text', text: 'nebula watermelon', originalText: 'nebula watermelon', isDeleted: false }]; const result = await api.saveSession(meta.id, JSON.stringify(scene)); if (!result.ok) throw new Error(result.error); });
  await page.keyboard.press('ControlOrMeta+k');
  const palette = page.getByRole('dialog', { name: 'Search and commands' });
  await palette.getByLabel('Search drawings and commands').fill('nebula watermelon');
  await expect(palette.getByText('nebula watermelon')).toBeVisible();
});

test('vault encrypts remote drawings and unlocks after reload', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  let settings = page.getByRole('dialog', { name: 'Storage' });
  await settings.getByRole('button', { name: 'Enable', exact: true }).click();
  await settings.getByLabel('New passphrase').fill('correct horse battery staple');
  await settings.getByLabel('Confirm passphrase').fill('correct horse battery staple');
  await settings.getByLabel("I understand a forgotten passphrase can't be recovered").check();
  await settings.getByRole('button', { name: 'Enable encryption' }).click();
  await expect(settings.getByText('Enabled · Unlocked')).toBeVisible({ timeout: 15000 });
  await settings.getByRole('button', { name: 'Close settings' }).click();
  await page.evaluate(async () => { const api = (window as any).drawchi; const meta = (await api.listSessions()).data[0]; const session = (await api.loadSession(meta.id)).data; const scene = JSON.parse(session.sceneJSON); scene.elements = [{ id: 'secret', type: 'text', text: 'secret nebula', originalText: 'secret nebula', isDeleted: false }]; await api.saveSession(meta.id, JSON.stringify(scene)); });
  await page.getByRole('button', { name: 'Save to…' }).click();
  const wizard = page.getByRole('dialog');
  await wizard.getByRole('button', { name: /^GitHub/ }).click(); await wizard.getByRole('button', { name: 'Next' }).click();
  await wizard.getByLabel('Paste your token').fill('valid-token'); await wizard.getByRole('button', { name: 'Next' }).click();
  await wizard.getByRole('button', { name: /alice\/drawings/ }).click(); await wizard.getByRole('button', { name: 'Next' }).click();
  await wizard.getByRole('button', { name: /diagrams/ }).click(); await wizard.getByRole('button', { name: 'Next' }).click(); await wizard.getByRole('button', { name: 'Next' }).click();
  await wizard.getByLabel('Encrypt this drawing').check(); await wizard.getByRole('button', { name: 'Save', exact: true }).click();
  await expect.poll(() => cloud.puts, { timeout: 20000 }).toBe(1);
  const payload = Buffer.from([...cloud.files.values()][0].content, 'base64').toString(); expect(JSON.parse(payload).type).toBe('drawvault-encrypted'); expect(payload).not.toContain('secret nebula');
  await page.reload(); await expect(page.getByRole('button', { name: 'Sync', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Sync', exact: true }).click();
  const unlock = page.getByRole('dialog', { name: 'Unlock drawchi' }); await unlock.getByLabel('Passphrase', { exact: true }).fill('incorrect password'); await unlock.getByRole('button', { name: 'Unlock', exact: true }).click();
  await expect(unlock.getByRole('alert')).toBeVisible({ timeout: 15000 });
  await unlock.getByLabel('Passphrase', { exact: true }).fill('correct horse battery staple'); await unlock.getByRole('button', { name: 'Unlock', exact: true }).click();
  await expect(unlock).toHaveCount(0, { timeout: 15000 }); await expect.poll(() => cloud.puts, { timeout: 20000 }).toBe(2);
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click(); settings = page.getByRole('dialog', { name: 'Storage' });
  await settings.getByRole('button', { name: 'Disable', exact: true }).click(); await settings.getByLabel('Current passphrase').fill('correct horse battery staple'); await settings.getByRole('button', { name: 'Disable encryption' }).click();
  await expect(settings.getByRole('alert')).toContainText(/encrypt/i, { timeout: 15000 });
});

test('settings trap focus and restore it after Escape', async ({ page, cloud }) => {
  await open(page);
  const trigger = page.getByRole('button', { name: 'Storage settings', exact: true }).last();
  await trigger.click();
  const dialog = page.getByRole('dialog', { name: 'Storage' });
  for (let i = 0; i < 25; i++) {
    await page.keyboard.press(i % 7 === 6 ? 'Shift+Tab' : 'Tab');
    expect(await dialog.evaluate((el) => el.contains(document.activeElement))).toBe(true);
  }
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expect(trigger).toBeFocused();
});

test('pagehide flushes pending canvas edits', async ({ page, cloud }) => {
  await open(page); await create(page); await page.getByRole('radio', { name: 'Rectangle' }).check({ force: true }); await draw(page);
  await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pagehide')));
  await expect.poll(async () => page.evaluate(async () => {
    const api = (window as any).drawchi; const meta = (await api.listSessions()).data[0];
    return JSON.parse((await api.loadSession(meta.id)).data.sceneJSON).elements.length;
  })).toBeGreaterThan(0);
});

async function makeUnsynced(page: Page) {
  await page.evaluate(async () => {
    const api = (window as any).drawchi; const meta = (await api.listSessions()).data[0];
    const s = (await api.loadSession(meta.id)).data; const scene = JSON.parse(s.sceneJSON);
    scene.source = 'unsynced-local-edit'; await api.saveSession(s.id, JSON.stringify(scene));
  });
  await page.reload(); await expect(page.locator('header').getByText('Modified')).toBeVisible();
}

test('pull latest over unsynced work asks first and can keep a copy', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page); await makeUnsynced(page);
  await page.getByRole('button', { name: 'Pull latest' }).click();
  const confirm = page.getByRole('dialog', { name: 'Replace your unsynced changes?' });
  await expect(confirm).toBeVisible();
  await expect.poll(() => confirm.evaluate((el) => el.contains(document.activeElement))).toBe(true);
  await confirm.getByRole('button', { name: 'Keep a copy and replace' }).click();
  await expect(page.getByRole('button', { name: /Untitled drawing \(local copy\)/ }).first()).toBeVisible();
  const copies = await page.evaluate(async () => {
    const api = (window as any).drawchi; const list = (await api.listSessions()).data;
    const copy = list.find((s: any) => s.title.includes('(local copy)'));
    return JSON.parse((await api.loadSession(copy.id)).data.sceneJSON).source;
  });
  expect(copies).toBe('unsynced-local-edit');
});

test('restoring over unsynced work focuses the confirmation above history', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page); await makeUnsynced(page);
  await page.getByRole('button', { name: 'History' }).click();
  const history = page.getByRole('dialog', { name: 'Version history' });
  await history.locator('.revision-row').first().getByRole('button').click();
  await history.getByRole('button', { name: 'Restore this version' }).click();
  const confirm = page.getByRole('dialog', { name: 'Replace your unsynced changes?' });
  await expect(confirm).toBeVisible();
  await expect.poll(() => confirm.evaluate((el) => el.contains(document.activeElement))).toBe(true);
  for (let i = 0; i < 6; i++) { await page.keyboard.press('Tab'); expect(await confirm.evaluate((el) => el.contains(document.activeElement))).toBe(true); }
  await confirm.getByRole('button', { name: 'Cancel' }).click();
  await expect(confirm).toHaveCount(0);
});

test('command palette runs the command that has keyboard focus', async ({ page, cloud }) => {
  await open(page); await create(page);
  const before = await page.evaluate(() => document.documentElement.dataset.theme);
  await page.keyboard.press('ControlOrMeta+k');
  const palette = page.getByRole('dialog', { name: /Search and command/ });
  await expect(palette).toBeVisible();
  for (let i = 0; i < 20; i++) {
    await page.keyboard.press('Tab');
    if ((await page.evaluate(() => document.activeElement?.textContent || '')).includes('Toggle theme')) break;
  }
  expect(await page.evaluate(() => document.activeElement?.textContent || '')).toContain('Toggle theme');
  await page.keyboard.press('Enter');
  await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).not.toBe(before);
});

async function savedElements(page: Page) {
  return page.evaluate(async () => {
    const api = (window as any).drawchi; const meta = (await api.listSessions()).data[0];
    return JSON.parse((await api.loadSession(meta.id)).data.sceneJSON).elements.filter((e: any) => !e.isDeleted).length;
  });
}

// Regression: Excalidraw's own popovers use role="dialog" aria-modal="true"; treating them as
// app modals made the workspace inert, and the first stroke of a new drawing was never saved.
test('the first stroke of a new drawing is saved, using the keyboard shortcut', async ({ page, cloud }) => {
  await open(page); await create(page);
  await draw(page); // presses "r" and drags, without clicking the toolbar first
  await expect.poll(() => savedElements(page)).toBe(1);
  await page.reload(); await expect(page.locator('.excalidraw canvas.interactive')).toBeVisible();
  await expect.poll(() => savedElements(page)).toBe(1);
});

test('choosing a tool opens its style panel without blocking the canvas', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('radio', { name: 'Rectangle' }).check({ force: true });
  await expect(page.locator('[inert]')).toHaveCount(0);
  const canvas = page.locator('.excalidraw canvas.interactive'); const box = (await canvas.boundingBox())!;
  await page.mouse.move(box.x + 400, box.y + 300); await page.mouse.down(); await page.mouse.move(box.x + 520, box.y + 380, { steps: 8 }); await page.mouse.up();
  await expect.poll(() => savedElements(page)).toBe(1);
  await page.keyboard.press('ControlOrMeta+k');
  await expect(page.getByRole('dialog', { name: /Search and command/ })).toBeVisible();
});

test('a second tab is warned and sees new drawings from the first', async ({ page, context, cloud }) => {
  await open(page);
  const second = await context.newPage(); await open(second);
  const warning = /also open in another tab/;
  await expect(page.getByText(warning)).toBeVisible({ timeout: 10000 });
  await expect(second.getByText(warning)).toBeVisible({ timeout: 10000 });
  await create(page);
  await expect(second.getByRole('button', { name: /Untitled drawing/ }).first()).toBeVisible();
  await second.close();
  await expect(page.getByText(warning)).toHaveCount(0);
});

test('Drive wizard can create a new folder and saves into it', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Save to…' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('button', { name: /^Google Drive/ }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  await dialog.getByRole('button', { name: 'New folder' }).click();
  await expect(dialog.getByLabel('Folder name')).toBeFocused();
  await dialog.getByLabel('Folder name').fill('Cancelled');
  await dialog.getByLabel('Folder name').press('Escape');
  await expect(dialog.getByLabel('Folder name')).toHaveCount(0);
  expect(cloud.folders.some(folder => folder.name === 'Cancelled')).toBe(false);
  await dialog.getByRole('button', { name: 'New folder' }).click();
  await dialog.getByLabel('Folder name').fill('Team diagrams');
  await dialog.getByLabel('Folder name').press('Enter');
  await dialog.getByRole('button', { name: 'Team diagrams', exact: true }).click();
  await dialog.getByRole('button', { name: 'Select folder' }).click();
  await expect(dialog.locator('.folder-preview')).toContainText('Team diagrams');
  expect(cloud.folders).toContainEqual(expect.objectContaining({ name: 'Team diagrams', parents: ['root'] }));
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
  expect([...cloud.drive.values()][0].parents).toEqual([cloud.folders.find(f => f.name === 'Team diagrams')!.id]);
});

test('Drive explorer picks any folder with Google Picker and moves folders to trash', async ({ page, cloud }) => {
  await open(page); await create(page);
  const dialog = await openDriveAccountStep(page);
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  await expect(dialog.getByRole('tab', { name: 'Shared drives' })).toHaveCount(0);
  await dialog.getByRole('button', { name: /Choose folder in Google Drive/ }).click();
  await expect(dialog.locator('.folder-preview')).toContainText('Diagrams');
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  await expect(dialog.getByRole('button', { name: 'Diagrams', exact: true })).toBeVisible();
  page.once('dialog', prompt => { void prompt.accept(); });
  await dialog.getByRole('button', { name: 'Move Diagrams to trash' }).click();
  await expect(dialog.getByRole('button', { name: 'Diagrams', exact: true })).toHaveCount(0);
  expect(cloud.folders.find(folder => folder.id === 'folder1')).toBeUndefined();
  await dialog.getByRole('button', { name: 'Select folder' }).click();
  await expect(dialog.locator('.folder-preview')).toContainText('My Drive');
});

async function saveDrawingToDrive(page: Page) {
  const dialog = await openDriveAccountStep(page);
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByLabel('File name').fill('Saved drawing');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
}

test('Drive import picker offers My Drive and shared drives and imports a picked file', async ({ page, cloud }) => {
  await open(page); await create(page); await saveDrawingToDrive(page);
  cloud.drive.set('existing-drive-file', {
    id: 'existing-drive-file',
    name: 'Shared plan.excalidraw',
    parents: ['folder1'],
    version: '1',
    content: JSON.stringify({ type: 'excalidraw', version: 2, source: 'test', elements: [], appState: {}, files: {} }),
    revisions: [{ id: '1', content: '{}', date: new Date().toISOString() }],
  });
  await page.evaluate(() => { (window as any).pickerChoice = { id: 'existing-drive-file', name: 'Shared plan.excalidraw' }; });
  const importButton = page.getByRole('button', { name: 'Import from Drive…' });
  await expect(importButton).toBeVisible();
  await importButton.click();
  await expect(page.getByRole('button', { name: 'Rename Shared plan' })).toBeVisible();
  await expect.poll(async () => page.evaluate(async () => (await (window as any).drawchi.listSessions()).data.length)).toBe(2);
  const views = await page.evaluate(() => (window as any).pickerViews.map((view: any) => ({ parent: view.parent, sharedDrives: view.sharedDrives })));
  expect(views).toEqual(expect.arrayContaining([expect.objectContaining({ parent: 'root' }), expect.objectContaining({ sharedDrives: true })]));
});

test('Drive import picker cancels cleanly and rejects unsupported files', async ({ page, cloud }) => {
  await open(page); await create(page); await saveDrawingToDrive(page);
  const importButton = page.getByRole('button', { name: 'Import from Drive…' });
  await expect(importButton).toBeVisible();
  await page.evaluate(() => { (window as any).cancelPicker = true; });
  await importButton.click();
  await expect(page.getByText('Selection cancelled.')).toBeVisible();
  await expect.poll(async () => page.evaluate(async () => (await (window as any).drawchi.listSessions()).data.length)).toBe(1);
  await page.evaluate(() => { (window as any).pickerChoice = { id: 'notes', name: 'notes.txt' }; });
  await importButton.click();
  await expect(page.getByText('Choose an .excalidraw or .excalidraw.enc file.')).toBeVisible();
  await expect.poll(async () => page.evaluate(async () => (await (window as any).drawchi.listSessions()).data.length)).toBe(1);
});
