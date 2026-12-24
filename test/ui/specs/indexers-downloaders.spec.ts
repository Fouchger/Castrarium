import { test, expect } from '@playwright/test';

test.describe('Indexers', () => {
  const pages = ['/indexers', '/indexers/search', '/indexers/history'];
  for (const path of pages) {
    test(`${path} loads`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
    });
  }
});

test.describe('Downloaders', () => {
  const pages = ['/downloaders/gluetun', '/downloaders/qbittorrent'];
  for (const path of pages) {
    test(`${path} loads`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
    });
  }
});
