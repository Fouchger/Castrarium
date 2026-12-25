import { test, expect } from '@playwright/test';

// The Series module, phase 1 (see issue #250) — just the library dashboard
// so far. No Calendar/Activity/Wanted pages yet; those need episode-level
// data (see issue #251), same reasoning as movies.spec.ts's own page list.
test.describe('Series module', () => {
  const pages = ['/series'];

  for (const path of pages) {
    test(`${path} loads`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
      await expect(page.locator('body')).not.toContainText('Application error');
    });
  }
});
