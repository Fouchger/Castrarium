import { test, expect } from '@playwright/test';

test.describe('Users & Permissions', () => {
  test('Users list loads for an admin', async ({ page }) => {
    await page.goto('/users');
    await expect(page).not.toHaveURL(/\/login/);
  });

  test("the logged-in admin's own settings pages load", async ({ page }) => {
    await page.goto('/users');
    // Click through to the first user row rather than hardcoding an id —
    // ids vary per instance, but there's always at least the admin.
    const firstUserLink = page.locator('a[href^="/users/"]').first();
    await expect(firstUserLink).toBeVisible();
    await firstUserLink.click();
    await expect(page).not.toHaveURL(/\/login/);
  });
});
