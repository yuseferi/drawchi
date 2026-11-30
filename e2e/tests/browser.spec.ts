import { test as base, expect, type Page } from '@playwright/test';
import { MockCloud } from '../mocks';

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
  await dialog.getByRole('button', { name: 'Save here' }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
}

test('smoke: opening a session does not enter a render loop', async ({ page, cloud }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', msg => { if (msg.type() === 'error' && /maximum update depth/i.test(msg.text())) errors.push(msg.text()); });
  await open(page); await create(page); await page.waitForTimeout(5000);
  expect(errors).toEqual([]);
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

test('GitHub wizard saves a new drawing', async ({ page, cloud }) => {
  await open(page); await create(page); await github(page);
  expect(cloud.puts).toBe(1); expect(cloud.files.size).toBe(1);
});

test('missing storage account can be moved to this browser', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.evaluate(async () => {
    const api = (window as any).drawvault;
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
  const sessions = await page.evaluate(async () => { const api = (window as any).drawvault; const list = await api.listSessions(); return Promise.all(list.data.map((s: any) => api.loadSession(s.id))); });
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

test('Drive wizard saves to the picked folder', async ({ page, cloud }) => {
  await open(page); await create(page);
  await page.getByRole('button', { name: 'Save to…' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('button', { name: /^Google Drive/ }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Continue with Google' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: /Choose folder in Drive/ }).click();
  await expect(dialog.getByText('Diagrams')).toBeVisible();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Next' }).click();
  await dialog.getByRole('button', { name: 'Save here' }).click();
  await expect(page.locator('header').getByText('Synced')).toBeVisible();
  expect([...cloud.drive.values()][0].parents).toEqual(['folder1']);
});

test('offline shows status and disables pull', async ({ page, context, cloud }) => {
  await open(page); await create(page); await github(page);
  await context.setOffline(true);
  await expect(page.getByText('Offline', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Pull latest' })).toBeDisabled();
});

test('export downloads an SVG', async ({ page, cloud }) => {
  await open(page); await create(page); await draw(page);
  await page.getByRole('button', { name: 'Export', exact: true }).click();
  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Download SVG' }).click();
  expect((await download).suggestedFilename()).toMatch(/\.svg$/);
});
