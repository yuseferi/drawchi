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
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2 + 90, box.y + box.height / 2 + 70, { steps: 8 });
  await page.mouse.up();
}

test('read-only snapshot link opens a viewer and saves an editable copy', async ({ page, context, cloud }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await open(page); await create(page); await draw(page);
  await page.getByRole('button', { name: 'Share', exact: true }).click();
  await page.getByRole('button', { name: /Copy read-only link/ }).click();
  await expect(page.getByRole('button', { name: /Snapshot link copied/ })).toBeVisible();
  const link = await page.evaluate(() => navigator.clipboard.readText());
  expect(link).toContain('#scene=v1.');

  const shared = await context.newPage();
  await shared.goto(link);
  await expect(shared.getByRole('heading', { name: 'Read-only snapshot' })).toBeVisible();
  await expect(shared.locator('.excalidraw')).toBeVisible();
  await shared.getByRole('button', { name: /Save a copy/ }).click();
  await expect(shared.getByRole('button', { name: 'Rename Shared snapshot' })).toBeVisible();
  expect(new URL(shared.url()).hash).toBe('');
  const scene = await shared.evaluate(async () => {
    const api = (window as any).drawchi;
    const list = await api.listSessions();
    const match = list.data.find((s: any) => s.title === 'Shared snapshot');
    return match ? (await api.loadSession(match.id)).data.sceneJSON : null;
  });
  expect(scene).toBeTruthy();
  expect(JSON.parse(scene).elements.length).toBeGreaterThan(0);
});

test('an invalid snapshot link shows an error and returns to the app', async ({ page, cloud }) => {
  await page.goto('/#scene=v1.gz.invalid');
  await expect(page.getByRole('heading', { name: "Couldn't open this snapshot" })).toBeVisible();
  await page.getByRole('alert').getByRole('button', { name: /Open drawchi/ }).click();
  await expect(page.getByRole('button', { name: 'New session' })).toBeVisible();
  expect(new URL(page.url()).hash).toBe('');
});