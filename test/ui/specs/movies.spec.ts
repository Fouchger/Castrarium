import { test, expect } from '@playwright/test';

// The Movies module — see the wiki's Movies page. Assumes at least one
// Root Folder is already registered (required before any page here is
// fully usable); the API suite's 06_movies.sh registers one at /data if
// none exists yet.
test.describe('Movies module', () => {
  const pages = [
    '/movies',
    '/movies/collections',
    '/movies/libraryimport',
    '/wanted',
    '/wanted/missing',
    '/wanted/cutoff-unmet',
    '/activity/queue',
    '/activity/history',
    '/calendar',
    '/settings/rootfolders',
  ];

  for (const path of pages) {
    test(`${path} loads`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
      await expect(page.locator('body')).not.toContainText('Application error');
    });
  }
});
