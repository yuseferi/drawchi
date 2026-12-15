import { test as base, expect, type Locator, type Page } from '@playwright/test';
import { MockCloud } from '../mocks';

const test = base.extend<{ cloud: MockCloud }>({
  cloud: async ({ context }, use) => {
    const cloud = new MockCloud();
    await cloud.install(context);
    await use(cloud);
    expect(cloud.unexpected).toEqual([]);
  },
});

async function inViewport(locator: Locator, page: Page) {
  await expect(locator).toBeVisible();
  const box = (await locator.boundingBox())!;
  const viewport = page.viewportSize()!;
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.y).toBeGreaterThanOrEqual(0);
  expect(box.x + box.width).toBeLessThanOrEqual(viewport.width + 1);
  expect(box.y + box.height).toBeLessThanOrEqual(viewport.height + 1);
}

async function noOverlap(locators: Locator[]) {
  const boxes = await Promise.all(locators.map(async locator => (await locator.boundingBox())!));
  for (let i = 0; i < boxes.length; i++) for (let j = i + 1; j < boxes.length; j++) {
    const a = boxes[i], b = boxes[j];
    expect(a.x + a.width <= b.x + 1 || b.x + b.width <= a.x + 1 || a.y + a.height <= b.y + 1 || b.y + b.height <= a.y + 1, `controls ${i} and ${j} overlap`).toBe(true);
  }
}

for (const viewport of [{ width: 320, height: 568 }, { width: 375, height: 667 }, { width: 430, height: 740 }, { width: 768, height: 700 }, { width: 900, height: 700 }, { width: 1280, height: 800 }]) {
  for (const start of ['Start drawing', 'Try a sample']) {
    test(`${start} editor controls fit at ${viewport.width}px`, async ({ page, cloud }) => {
      await page.setViewportSize(viewport);
      await page.goto('/');
      await page.getByRole('button', { name: start }).click();
      const header = page.locator('header');
      const title = header.getByRole('button', { name: /^Rename / });
      const save = header.getByRole('button', { name: 'Save to…' });
      const share = header.getByRole('button', { name: 'Share', exact: true });
      const exp = header.getByRole('button', { name: 'Export', exact: true });
      const location = header.getByRole('button', { name: /This browser/ });
      const tags = header.getByRole('button', { name: 'Add tags' });
      const menu = header.getByRole('button', { name: 'Toggle sidebar' });
      const actions = [title, save, share, exp, location, tags, menu];
      if (viewport.width <= 1050) actions.push(header.getByRole('button', { name: 'More actions' }));
      for (const action of actions) await inViewport(action, page);
      await noOverlap(actions);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      const canvas = page.locator('.excalidraw canvas.interactive');
      await expect(canvas).toBeVisible();
      expect((await canvas.boundingBox())!.height).toBeGreaterThan(300);

      await title.click();
      await header.getByLabel('Session title').fill('A much longer drawing title that needs room');
      await header.getByLabel('Session title').press('Enter');
      await inViewport(header.getByRole('button', { name: /^Rename A much longer/ }), page);
      await location.click(); await inViewport(page.locator('.location-menu'), page);
      await exp.click(); await inViewport(page.locator('.export-menu'), page);
      await share.click(); await inViewport(page.locator('.share-menu'), page);
      await page.keyboard.press('Escape'); await expect(share).toBeFocused();
      await tags.click(); await inViewport(page.locator('.tag-editor'), page);
      await page.getByRole('button', { name: 'Close tag editor' }).click();
      if (viewport.width <= 1050) {
        await expect(header.locator('.desktop-secondary')).toHaveCount(2);
        for (const direct of await header.locator('.desktop-secondary').all()) await expect(direct).toBeHidden();
        const more = header.getByRole('button', { name: 'More actions' });
        await more.click(); await inViewport(page.locator('.more-menu'), page);
        for (const name of ['Pull latest', 'History']) {
          const action = page.getByRole('button', { name, exact: true });
          await expect(action).toHaveCount(1);
          await expect(action).toBeVisible();
          await expect(action).toBeDisabled();
        }
        await page.keyboard.press('Escape'); await expect(more).toBeFocused();
      } else {
        for (const action of await header.locator('.desktop-secondary').all()) await expect(action).toBeVisible();
        await expect(header.getByRole('button', { name: 'More actions' })).toHaveCount(0);
      }
      if (viewport.width <= 600) {
        await menu.click(); await expect(page.getByRole('button', { name: 'New session' })).toBeVisible();
        await page.getByRole('button', { name: 'Close sidebar' }).click({ position: { x: viewport.width - 10, y: 10 } });
        await expect(page.getByRole('button', { name: 'New session' })).toBeHidden();
      }
      expect(cloud.puts).toBe(0);
    });
  }
}

test('mobile templates explain the empty state, wrap names and keep removal keyboard-accessible', async ({ page, cloud }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  await page.goto('/');
  const sidebar = page.getByRole('button', { name: 'Toggle sidebar' });
  const templates = page.getByRole('button', { name: 'Drawing templates' });
  const dialog = page.getByRole('dialog', { name: 'Start from a template' });
  await sidebar.click(); await templates.click();
  await expect(dialog.getByText('No templates yet. Start or open a drawing to save it as a template.')).toBeVisible();
  await expect(dialog.getByText(/aren’t included in workspace backups/)).toBeVisible();
  await expect(dialog.getByRole('button', { name: 'Save template' })).toHaveCount(0);
  await page.keyboard.press('Escape');

  await page.getByRole('button', { name: 'New session' }).click();
  await sidebar.click(); await templates.click();
  const name = 'Architecture outline for the mobile team and development collaborators';
  await dialog.getByLabel('Save current drawing as a template').fill(name);
  await dialog.getByRole('button', { name: 'Save template' }).click();
  await expect(dialog.getByRole('status')).toContainText('Saved');
  const title = dialog.locator('.template-title');
  await expect(title).toHaveText(name);
  expect(await title.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);

  const remove = dialog.getByRole('button', { name: `Remove ${name}` });
  const keep = dialog.getByRole('button', { name: 'Keep' });
  const confirm = dialog.getByRole('button', { name: `Confirm remove ${name}` });
  await remove.focus(); await inViewport(remove, page); await page.keyboard.press('Enter');
  await expect(keep).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(confirm).toHaveCount(0);
  await expect(remove).toBeFocused();
  await page.keyboard.press('Enter'); await keep.click();
  await expect(remove).toBeFocused();
  await expect(title).toHaveText(name);
  await page.keyboard.press('Enter'); await confirm.click();
  await expect(dialog.getByRole('status')).toContainText('Removed');
  await expect(dialog).toBeFocused();
});

test('mobile GitHub saving exposes sync and history', async ({ page, cloud }) => {
  await page.setViewportSize({ width: 375, height: 667 });
  await page.goto('/'); await page.getByRole('button', { name: 'Start drawing' }).click();
  await page.getByRole('button', { name: 'Save to…' }).click();
  const dialog = page.getByRole('dialog');
  await inViewport(dialog, page);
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
  await expect(page.getByRole('button', { name: 'Sync', exact: true })).toBeVisible();
  await expect.poll(() => cloud.puts).toBe(1);
  const header = page.locator('header');
  const remoteActions = [header.getByRole('button', { name: /^Rename / }), header.getByRole('button', { name: 'Sync', exact: true }), header.getByRole('button', { name: 'Share', exact: true }), header.getByRole('button', { name: 'Export', exact: true }), header.getByRole('button', { name: 'More actions' }), header.locator('.location-chip'), header.getByRole('button', { name: 'Add tags' })];
  for (const action of remoteActions) await inViewport(action, page);
  await noOverlap(remoteActions);
  await page.getByRole('button', { name: 'Share', exact: true }).click();
  await inViewport(page.locator('.share-menu'), page);
  await expect(page.getByRole('button', { name: 'Copy file link' })).toBeVisible();
  await page.getByRole('button', { name: 'More actions' }).click();
  for (const name of ['Pull latest', 'History']) {
    const action = page.getByRole('button', { name, exact: true });
    await expect(action).toHaveCount(1);
    await expect(action).toBeEnabled();
  }
  await page.locator('.more-menu').getByRole('button', { name: 'History' }).click();
  await inViewport(page.getByRole('dialog', { name: 'Version history' }), page);
});

test('compact vault action appears only in More', async ({ page, cloud }) => {
  await page.setViewportSize({ width: 375, height: 667 });
  await page.goto('/'); await page.getByRole('button', { name: 'Start drawing' }).click();
  await page.getByRole('button', { name: 'More actions' }).click();
  await page.getByRole('button', { name: 'Storage settings', exact: true }).click();
  const settings = page.getByRole('dialog', { name: 'Storage' });
  await settings.getByRole('button', { name: 'Enable', exact: true }).click();
  await settings.getByLabel('New passphrase').fill('correct horse battery staple');
  await settings.getByLabel('Confirm passphrase').fill('correct horse battery staple');
  await settings.getByLabel("I understand a forgotten passphrase can't be recovered").check();
  await settings.getByRole('button', { name: 'Enable encryption' }).click();
  await expect(settings.getByText('Enabled · Unlocked')).toBeVisible({ timeout: 15000 });
  await settings.getByRole('button', { name: 'Close settings' }).click();
  await expect(page.locator('.vault-header')).toBeHidden();
  await page.getByRole('button', { name: 'More actions' }).click();
  const lock = page.getByRole('button', { name: 'Lock drawchi', exact: true });
  await expect(lock).toHaveCount(1);
  await expect(lock).toBeVisible();
  await lock.click();
  await page.getByRole('button', { name: 'More actions' }).click();
  await expect(page.getByRole('button', { name: 'Unlock drawchi', exact: true })).toHaveCount(1);
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect(page.locator('.vault-header')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Unlock drawchi', exact: true })).toHaveCount(1);
  expect(cloud.puts).toBe(0);
});

test.describe('touch input', () => {
  test.use({ viewport: { width: 375, height: 667 }, isMobile: true, hasTouch: true });
  test('can tap More and Share without duplicate actions', async ({ page, cloud }) => {
    await page.goto('/');
    await page.getByRole('button', { name: 'Start drawing' }).tap();
    await page.getByRole('button', { name: 'More actions' }).tap();
    await expect(page.getByRole('button', { name: 'History', exact: true })).toHaveCount(1);
    await page.getByRole('button', { name: 'Share', exact: true }).tap();
    await expect(page.locator('.more-menu')).toHaveCount(0);
    await inViewport(page.locator('.share-menu'), page);
    await expect(page.getByRole('button', { name: 'Export .excalidraw' })).toBeVisible();
    expect(cloud.puts).toBe(0);
  });
});

test('mobile canvas edit persists and storage settings are reachable', async ({ page, cloud }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  await page.goto('/'); await page.getByRole('button', { name: 'Start drawing' }).click();
  const canvas = page.locator('.excalidraw canvas.interactive');
  await expect(canvas).toBeVisible();
  const box = (await canvas.boundingBox())!;
  await page.keyboard.press('r');
  await page.mouse.move(box.x + box.width * .5, box.y + box.height * .55);
  await page.mouse.down(); await page.mouse.move(box.x + box.width * .5 + 55, box.y + box.height * .55 + 50, { steps: 8 }); await page.mouse.up();
  const elements = () => page.evaluate(async () => {
    const api = (window as any).drawchi;
    const session = (await api.listSessions()).data[0];
    return JSON.parse((await api.loadSession(session.id)).data.sceneJSON).elements.filter((element: any) => !element.isDeleted).length;
  });
  await expect.poll(elements).toBe(1);
  await page.reload(); await expect(page.getByRole('button', { name: 'Rename Untitled drawing' })).toBeVisible();
  await expect.poll(elements).toBe(1);
  await page.getByRole('button', { name: 'More actions' }).click();
  await page.locator('.more-menu').getByRole('button', { name: 'Storage settings' }).click();
  await inViewport(page.getByRole('dialog'), page);
  expect(cloud.puts).toBe(0);
});
