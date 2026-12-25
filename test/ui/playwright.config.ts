import { defineConfig, devices } from '@playwright/test';

// See ./README.md. Requires CASTRARIUM_BASE_URL and a storageState.json
// captured via `pnpm run login` (capture-auth.js) before these can run.
// No default: localhost:5056 is usually a real install.
const baseURL = process.env.CASTRARIUM_BASE_URL;
if (!baseURL) {
  throw new Error('Set CASTRARIUM_BASE_URL to the instance under test');
}

export default defineConfig({
  testDir: './specs',
  fullyParallel: false, // specs share one live instance's data; avoid races
  workers: 1, // files would otherwise run in parallel against the same data
  retries: 0,
  reporter: [['html', { outputFolder: 'playwright-report', open: 'never' }]],
  outputDir: 'test-results',
  use: {
    baseURL,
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
