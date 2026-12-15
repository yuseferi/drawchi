import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL: 'http://localhost:4300',
    trace: 'on-first-retry',
    serviceWorkers: 'block',
    ...devices['Desktop Chrome'],
    launchOptions: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH
      ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH } : {},
  },
  projects: [{ name: 'chromium', use: { browserName: 'chromium' } }],
  webServer: [{
    command: 'npx vite preview --port 4300 --strictPort',
    cwd: '../web',
    url: 'http://localhost:4300',
    reuseExistingServer: !process.env.CI,
  }, ...(process.env.DRAWCHI_COLLAB_TEST ? [{
    command: 'node server.mjs',
    cwd: '../collaboration-relay',
    url: 'http://localhost:4310/healthz',
    env: { HOST: 'localhost', PORT: '4310', ALLOWED_ORIGINS: 'http://localhost:4300' },
  }] : [])],
});
