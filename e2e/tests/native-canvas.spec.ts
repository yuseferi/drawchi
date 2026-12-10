import { test as base, expect, type Page } from '@playwright/test';
import type {} from '../../web/src/types/drawchi';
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
  return { right: { x: cx + 140, y: cy + 45 } };
}

type StoredElement = {
  id: string;
  type: string;
  y: number;
  height: number;
  isDeleted?: boolean;
  points?: [number, number][];
  startBinding?: { elementId: string } | null;
  boundElements?: { type: string; id: string }[] | null;
};

async function savedScene(page: Page): Promise<StoredElement[]> {
  return page.evaluate(async () => {
    const id = localStorage.getItem('goexcali_active_session');
    if (!id) throw new Error('No active drawing');
    const session = await window.drawchi.loadSession(id);
    if (!session.ok || !session.data) throw new Error(session.error ?? 'Could not load active drawing');
    return (JSON.parse(session.data.sceneJSON) as { elements: StoredElement[] }).elements;
  });
}

test('native canvas preserves off-center arrow bindings through undo, redo, and reload', async ({ page, cloud }) => {
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await open(page); await create(page);
  const { right } = await rectangle(page);
  const customButtons = page.getByRole('button', { name: /Add connected (arrow|shape)/ });

  // Hover the border and select the rectangle: Excalidraw offers no custom connect buttons.
  await page.mouse.click(right.x + 220, right.y + 100);
  await page.mouse.move(right.x, right.y, { steps: 4 });
  await expect(customButtons).toHaveCount(0);
  await page.mouse.click(right.x, right.y);
  await expect(customButtons).toHaveCount(0);

  // Draw a native arrow starting near, but off, the middle of the right edge.
  const offset = 12;
  await page.keyboard.press('a');
  await page.mouse.move(right.x, right.y - offset);
  await page.mouse.down();
  await page.mouse.move(right.x + 180, right.y - offset, { steps: 10 });
  await page.mouse.up();

  const live = (elements: StoredElement[], type: string) => elements.filter(element => element.type === type && !element.isDeleted);
  let elements: StoredElement[] = [];
  await expect.poll(async () => { elements = await savedScene(page); return live(elements, 'arrow').length; }, { timeout: 5000 }).toBe(1);

  const arrow = live(elements, 'arrow')[0];
  const shape = live(elements, 'rectangle')[0];
  expect(arrow.startBinding?.elementId, 'the arrow binds to the shape').toBe(shape.id);
  expect(shape.boundElements?.some(binding => binding.id === arrow.id && binding.type === 'arrow'), 'the shape knows about the arrow').toBe(true);
  // The start endpoint is not forced to the edge midpoint.
  const startY = arrow.y + (arrow.points?.[0]?.[1] ?? NaN);
  const edgeY = shape.y + shape.height / 2;
  expect(Math.abs(startY - edgeY), `arrow start ${startY} should stay off the edge middle ${edgeY}`).toBeGreaterThan(offset / 2);

  // Native undo removes the arrow only.
  await page.keyboard.press('ControlOrMeta+z');
  await expect.poll(async () => { elements = await savedScene(page); return live(elements, 'arrow').length; }, { timeout: 5000 }).toBe(0);
  expect(live(elements, 'rectangle').map(element => element.id)).toEqual([shape.id]);

  // Native redo brings it back, still bound.
  await page.keyboard.press('ControlOrMeta+Shift+z');
  await expect.poll(async () => { elements = await savedScene(page); return live(elements, 'arrow').length; }, { timeout: 5000 }).toBe(1);
  expect(live(elements, 'arrow')[0].startBinding?.elementId).toBe(shape.id);

  // After reload, moving the rectangle should also move the bound arrow's start.
  await page.reload();
  await expect(page.locator('.excalidraw canvas.interactive')).toBeVisible();
  await page.mouse.click(right.x, right.y);
  await page.keyboard.press('Shift+ArrowDown');
  await expect.poll(async () => {
    elements = await savedScene(page);
    const movedArrow = live(elements, 'arrow')[0];
    return movedArrow.y + (movedArrow.points?.[0]?.[1] ?? NaN);
  }).toBeGreaterThan(startY);
  expect(live(elements, 'arrow')[0].startBinding?.elementId).toBe(shape.id);

  expect(errors).toEqual([]);
});
