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

// A rectangle drawn from the canvas centre, so the border midpoints are predictable.
async function rectangle(page: Page) {
  const canvas = page.locator('.excalidraw canvas.interactive');
  await expect(canvas).toBeVisible();
  const box = (await canvas.boundingBox())!;
  const cx = box.x + box.width / 2, cy = box.y + box.height / 2;
  await page.keyboard.press('r');
  await page.mouse.move(cx, cy);
  await page.mouse.down();
  await page.mouse.move(cx + 140, cy + 90, { steps: 8 });
  await page.mouse.up();
  return { canvas, right: { x: cx + 140, y: cy + 45 }, inside: { x: cx + 70, y: cy + 45 } };
}

test('quick add: hovering a shape border offers an arrow and a connected shape', async ({ page, cloud }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await open(page); await create(page);
  const { canvas, right, inside } = await rectangle(page);
  const arrow = page.getByRole('button', { name: 'Add connected arrow' });
  const shape = page.getByRole('button', { name: 'Add connected shape' });

  // Deselect the newly drawn rectangle to test the hover-only affordance.
  await page.mouse.click(right.x + 220, right.y + 100);
  // Nothing is offered with the pointer over the shape's middle or empty canvas.
  await page.mouse.move(inside.x, inside.y);
  await expect(arrow).toHaveCount(0);
  await expect(shape).toHaveCount(0);

  // Hovering the right border midpoint offers both actions.
  await page.mouse.move(right.x, right.y, { steps: 4 });
  await expect(arrow).toBeVisible();
  await expect(shape).toBeVisible();

  const before = await canvas.screenshot();
  await arrow.click();
  await expect(arrow).toHaveCount(0);
  await page.waitForTimeout(250);
  const after = await canvas.screenshot();
  expect(Buffer.compare(before, after), 'the arrow should be drawn on the canvas').not.toBe(0);

  // The same affordance adds a rectangle connected by an arrow.
  await page.mouse.move(right.x, right.y, { steps: 4 });
  await expect(shape).toBeVisible();
  const beforeShape = await canvas.screenshot();
  await shape.click();
  await page.waitForTimeout(250);
  const afterShape = await canvas.screenshot();
  expect(Buffer.compare(beforeShape, afterShape), 'the connected shape should be drawn').not.toBe(0);

  expect(errors).toEqual([]);
});

type StoredElement = { id: string; type: string; x: number; y: number; width: number; height: number; isDeleted?: boolean; points?: [number, number][]; startBinding?: { elementId: string; focus: number } | null; boundElements?: { type: string; id: string }[] | null };

async function savedScene(page: Page): Promise<StoredElement[]> {
  const blobs = await page.evaluate(() => new Promise<string[]>((resolve, reject) => {
    const request = indexedDB.open('goexcali', 1);
    request.onerror = () => reject(request.error);
    request.onsuccess = () => {
      const store = request.result.transaction('scenes', 'readonly').objectStore('scenes').getAll();
      store.onerror = () => reject(store.error);
      store.onsuccess = () => resolve(store.result as string[]);
    };
  }));
  const scenes = blobs.map(blob => { try { return JSON.parse(blob) as { elements?: StoredElement[] }; } catch { return { elements: [] }; } });
  return scenes.map(scene => scene.elements || []).sort((a, b) => b.length - a.length)[0] || [];
}

test('arrows: a hand-drawn arrow snaps to the middle of the shape edge', async ({ page, cloud }) => {
  await open(page); await create(page);
  const { right } = await rectangle(page);
  // Start the arrow a little above the right edge midpoint, as a human would.
  await page.keyboard.press('a');
  await page.mouse.move(right.x, right.y - 12);
  await page.mouse.down();
  await page.mouse.move(right.x + 180, right.y - 12, { steps: 10 });
  await page.mouse.up();

  let elements: StoredElement[] = [];
  await expect.poll(async () => { elements = await savedScene(page); return elements.filter(element => element.type === 'arrow' && !element.isDeleted).length; }, { timeout: 5000 }).toBe(1);

  const arrow = elements.find(element => element.type === 'arrow')!;
  const shape = elements.find(element => element.type === 'rectangle')!;
  expect(arrow.startBinding?.elementId, 'the arrow binds to the shape').toBe(shape.id);
  expect(arrow.startBinding?.focus, 'the binding is centred').toBe(0);
  // Start endpoint (points[0]) should sit on the edge midpoint, not where the drag began.
  const startY = arrow.y + (arrow.points?.[0]?.[1] ?? NaN);
  const edgeY = shape.y + shape.height / 2;
  expect(Math.abs(startY - edgeY), `arrow start ${startY} should be the edge middle ${edgeY}`).toBeLessThan(1);
  expect(shape.boundElements?.some(binding => binding.id === arrow.id && binding.type === 'arrow'), 'the shape knows about the arrow').toBe(true);
});

test('quick add: handles stay hidden while drawing with a shape tool', async ({ page, cloud }) => {
  await open(page); await create(page);
  const { right } = await rectangle(page);
  await page.keyboard.press('r');
  await page.mouse.move(right.x, right.y, { steps: 4 });
  await expect(page.getByRole('button', { name: 'Add connected arrow' })).toHaveCount(0);
});

test('quick add: selected shapes offer keyboard controls and shortcuts', async ({ page, cloud }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await open(page); await create(page);
  const { canvas } = await rectangle(page);
  await page.keyboard.press('ControlOrMeta+a');
  const arrow = page.getByRole('button', { name: 'Add connected arrow' });
  const shape = page.getByRole('button', { name: 'Add connected shape' });
  await expect(arrow).toBeVisible();
  await expect(shape).toBeVisible();
  await expect(arrow).toHaveAttribute('aria-keyshortcuts', 'Alt+A');
  await expect(shape).toHaveAttribute('aria-keyshortcuts', 'Alt+N');
  await arrow.focus();
  await expect(arrow).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(shape).toBeFocused();
  const before = await canvas.screenshot();
  await page.keyboard.press('Alt+a');
  await expect.poll(async () => (await savedScene(page)).filter(element => element.type === 'arrow' && !element.isDeleted).length, { timeout: 5000 }).toBe(1);
  expect(Buffer.compare(before, await canvas.screenshot())).not.toBe(0);
  expect(errors).toEqual([]);
});
