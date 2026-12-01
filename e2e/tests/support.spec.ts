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

test('support: the sidebar footer links to GitHub Sponsors without breaking the footer', async ({ page, cloud }) => {
  await open(page);
  const link = page.getByRole('link', { name: /Sponsor/ });
  await expect(link).toBeVisible();
  await expect(link).toHaveAttribute('href', 'https://github.com/sponsors/yuseferi');
  await expect(link).toHaveAttribute('target', '_blank');

  const footer = await page.evaluate(() => {
    const element = document.querySelector('.sidebar-footer')!;
    const nav = element.querySelector('.sidebar-page-links')!;
    return { scroll: element.scrollWidth, client: element.clientWidth, navScroll: nav.scrollWidth, navClient: nav.clientWidth };
  });
  expect(footer.scroll, 'the footer must not overflow the sidebar').toBeLessThanOrEqual(footer.client + 1);
  expect(footer.navScroll).toBeLessThanOrEqual(footer.navClient + 1);
});
