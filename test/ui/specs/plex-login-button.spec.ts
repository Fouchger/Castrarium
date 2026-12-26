import { test, expect } from '@playwright/test';

// The orange "Login with Plex" button must keep its colour in the dark theme,
// which is the default (#299). Signed out, with Plex reported as the media
// server so the login page offers the button.
test.use({ storageState: { cookies: [], origins: [] } });

test('Plex login button is orange in the dark theme', async ({ page }) => {
  await page.route('**/api/v1/settings/public', async (route) => {
    const response = await route.fetch();
    const settings = await response.json();
    await route.fulfill({
      response,
      json: { ...settings, mediaServerType: 1, mediaServerLogin: true },
    });
  });
  await page.goto('/login');

  const button = page.getByTestId('plex-login-button');
  await expect(page.locator('html')).toHaveClass(/\bdark\b/);
  await expect(button).toHaveCSS('background-color', 'rgba(204, 123, 25, 0.3)');
  await expect(button).toHaveCSS('border-top-color', 'rgb(204, 123, 25)');

  await button.hover();
  await expect(button).toHaveCSS('background-color', 'rgba(204, 123, 25, 0.7)');
});
