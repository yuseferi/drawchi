// Run: cd e2e && node scripts/og-card.mjs (optionally set PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH).
import { chromium } from '@playwright/test';
import { fileURLToPath, pathToFileURL } from 'node:url';

const pagePath = fileURLToPath(new URL('../og.html', import.meta.url));
const output = fileURLToPath(new URL('../../web/public/og.png', import.meta.url));
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined });
try {
  const page = await browser.newPage({ viewport: { width: 1200, height: 630 }, deviceScaleFactor: 1 });
  await page.goto(pathToFileURL(pagePath).href);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: output });
  console.log(`Saved ${output} (1200×630)`);
} finally {
  await browser.close();
}
