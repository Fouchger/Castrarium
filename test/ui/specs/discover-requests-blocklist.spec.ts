import { test, expect } from '@playwright/test';

test.describe('Discover', () => {
  test('home page (Discover) loads with content', async ({ page }) => {
    await page.goto('/');
    await expect(page).not.toHaveURL(/\/login/);
  });

  test('Discover > Movies loads', async ({ page }) => {
    await page.goto('/discover/movies');
    await expect(page).not.toHaveURL(/\/login/);
  });

  test('Discover > Trending loads', async ({ page }) => {
    await page.goto('/discover/trending');
    await expect(page).not.toHaveURL(/\/login/);
  });

  test('Discover > Watchlist loads', async ({ page }) => {
    await page.goto('/discover/watchlist');
    await expect(page).not.toHaveURL(/\/login/);
  });

  test('a movie detail page loads (Big Buck Bunny, tmdb 10378)', async ({ page }) => {
    await page.goto('/movie/10378');
    await expect(page).not.toHaveURL(/\/login/);
    await expect(page.getByRole('heading', { name: /Big Buck Bunny/ })).toBeVisible();
  });

  test('searching from the header returns results', async ({ page }) => {
    await page.goto('/');
    const search = page.getByPlaceholder('Search Movies & Series');
    await search.fill('Big Buck Bunny');
    // Debounced client-side search; give it a moment to render results.
    await expect(page.getByText('Big Buck Bunny').first()).toBeVisible({ timeout: 10_000 });
  });
});

test.describe('Requests', () => {
  test('Requests page loads', async ({ page }) => {
    await page.goto('/requests');
    await expect(page).not.toHaveURL(/\/login/);
  });
});

test.describe('Blocklist', () => {
  test('Blocklist page loads', async ({ page }) => {
    await page.goto('/blocklist');
    await expect(page).not.toHaveURL(/\/login/);
  });
});
