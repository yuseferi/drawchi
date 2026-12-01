import { test as base, expect, type Page } from '@playwright/test';
import { MockCloud } from '../mocks';

const test = base.extend<{ cloud: MockCloud }>({
  cloud: async ({ context }, use) => {
    const cloud = new MockCloud();
    await cloud.install(context);
    await use(cloud);
    expect(cloud.unexpected).toEqual([]);
  },
});

async function sessions(page: Page) {
  return page.evaluate(async () => {
    const api = (window as any).drawchi;
    const list = (await api.listSessions()).data;
    return Promise.all(list.map(async (item: { id: string }) => (await api.loadSession(item.id)).data));
  });
}

for (const viewport of [{ width: 1280, height: 800 }, { width: 375, height: 812 }]) {
  test(`welcome is usable at ${viewport.width}px`, async ({ page, cloud }) => {
    await page.setViewportSize(viewport);
    await page.goto('/');
    await expect(page.getByRole('heading', { name: 'Diagrams you can keep.' })).toBeVisible();
    const start = page.getByRole('button', { name: 'Start drawing' });
    const sample = page.getByRole('button', { name: 'Try a sample' });
    await expect(start).toBeInViewport();
    await expect(sample).toBeInViewport();
    expect(await sessions(page)).toHaveLength(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    expect(cloud.puts).toBe(0);
  });
}

test('start drawing opens a blank browser session', async ({ page, cloud }) => {
  const cloudRequests: string[] = [];
  page.on('request', req => { if (/api\.github\.com|googleapis\.com/.test(req.url())) cloudRequests.push(req.url()); });
  await page.goto('/');
  await page.getByRole('button', { name: 'Start drawing' }).click();
  await expect(page.getByRole('button', { name: 'Rename Untitled drawing' })).toBeVisible();
  const saved = await sessions(page);
  expect(saved).toHaveLength(1);
  expect(saved[0].location.provider).toBe('browser');
  expect(JSON.parse(saved[0].sceneJSON).elements).toEqual([]);
  expect(cloudRequests).toEqual([]);
  expect(cloud.puts).toBe(0);
});

test('sample is editable, saved locally and restored on reload', async ({ page, cloud }) => {
  const cloudRequests: string[] = [];
  page.on('request', req => { if (/api\.github\.com|googleapis\.com/.test(req.url())) cloudRequests.push(req.url()); });
  await page.goto('/');
  await page.getByRole('button', { name: 'Try a sample' }).click();
  await expect(page.getByRole('button', { name: 'Rename A little idea' })).toBeVisible();
  let saved = await sessions(page);
  expect(saved).toHaveLength(1);
  expect(saved[0].location.provider).toBe('browser');
  const initial = JSON.parse(saved[0].sceneJSON).elements;
  expect(initial.filter((e: any) => e.type === 'rectangle')).toHaveLength(3);
  expect(initial.filter((e: any) => e.type === 'arrow')).toHaveLength(2);
  expect(initial.some((e: any) => e.text === 'Make a plan')).toBe(true);

  const canvas = page.locator('.excalidraw canvas.interactive');
  await expect(canvas).toBeVisible();
  const box = (await canvas.boundingBox())!;
  await page.keyboard.press('r');
  await page.mouse.move(box.x + box.width * .75, box.y + box.height * .7);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width * .75 + 70, box.y + box.height * .7 + 55, { steps: 8 });
  await page.mouse.up();
  await expect.poll(async () => JSON.parse((await sessions(page))[0].sceneJSON).elements.filter((e: any) => e.type === 'rectangle' && !e.isDeleted).length).toBe(4);
  saved = await sessions(page);
  const editedIds = JSON.parse(saved[0].sceneJSON).elements.map((e: any) => e.id);
  await page.reload();
  await expect(page.getByRole('button', { name: 'Rename A little idea' })).toBeVisible();
  expect(JSON.parse((await sessions(page))[0].sceneJSON).elements.map((e: any) => e.id)).toEqual(editedIds);
  expect(cloudRequests).toEqual([]);
  expect(cloud.puts).toBe(0);
  expect(cloud.drive.size).toBe(0);
});

test('a failed sample save reports an error and removes the blank session', async ({ page, cloud }) => {
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'Try a sample' })).toBeVisible();
  await page.evaluate(() => { (window as any).drawchi.saveSession = async () => ({ ok: false, error: 'Sample save failed' }); });
  await page.getByRole('button', { name: 'Try a sample' }).click();
  await expect(page.locator('.toast-error')).toContainText('Sample save failed');
  expect(await sessions(page)).toHaveLength(0);
  expect(cloud.puts).toBe(0);
});
