import { test, expect } from '@playwright/test';

// The Series module, phases 1-2 (see issues #250, #251) — the library
// dashboard plus the episode-level pages #251 added. No Activity
// (Queue/History) yet; that needs automation (#252), not just
// library/episode data.
test.describe('Series module', () => {
  const pages = [
    '/series',
    '/series/libraryimport',
    '/wanted/episodes-missing',
    '/wanted/episodes-cutoff-unmet',
  ];

  for (const path of pages) {
    test(`${path} loads`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
      await expect(page.locator('body')).not.toContainText('Application error');
    });
  }
});
