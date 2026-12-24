import { defineConfig, devices } from '@playwright/test';

// See ./README.md. Requires CASTRARIUM_BASE_URL and a storageState.json
// captured via `pnpm run login` (capture-auth.js) before these can run.
export default defineConfig({
  testDir: './specs',
  fullyParallel: false, // specs share one live instance's data; avoid races
  retries: 0,
  reporter: [['html', { outputFolder: 'playwright-report', open: 'never' }]],
  outputDir: 'test-results',
  use: {
    baseURL: process.env.CASTRARIUM_BASE_URL || 'http://localhost:5056',
    storageState: 'storageState.json',
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
    video: 'retain-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
});
