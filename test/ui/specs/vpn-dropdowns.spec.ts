import { test, expect } from '@playwright/test';

// Server Countries and Timezone are dropdowns, and what is picked is saved.
test('gluetun countries and timezone are picked from lists', async ({ page }) => {
  await page.goto('/downloaders/gluetun');
  await page.locator('#vpnServiceProvider').selectOption('nordvpn');

  const pick = async (id: string, name: string) => {
    await page.locator(`#${id}`).fill(name);
    await page.getByRole('option', { name, exact: true }).click();
  };
  await pick('serverCountries', 'Netherlands');
  await pick('serverCountries', 'New Zealand');
  await page.keyboard.press('Escape');
  await pick('tz', 'Pacific/Auckland');

  const request = page.waitForRequest(
    (r) => r.url().endsWith('/api/v1/settings/gluetun') && r.method() === 'POST'
  );
  await page.getByRole('button', { name: 'Save Changes' }).click();
  expect((await request).postDataJSON()).toMatchObject({
    serverCountries: 'Netherlands,New Zealand',
    tz: 'Pacific/Auckland',
  });

  // A provider with no country list keeps the free-text box.
  await page.locator('#vpnServiceProvider').selectOption('windscribe');
  await expect(page.locator('input[name="serverCountries"]')).toHaveValue(
    'Netherlands,New Zealand'
  );
});

test('qBittorrent timezone is picked from a list', async ({ page }) => {
  await page.goto('/downloaders/qbittorrent');
  await page.locator('#tz').fill('Europe/London');
  await expect(
    page.getByRole('option', { name: 'Europe/London', exact: true })
  ).toBeVisible();
});

// The WebUI's own port is host-only, so the button goes through this app (#327).
test('Open WebUI links to the WebUI served by this app', async ({ page }) => {
  await page.goto('/downloaders/qbittorrent');
  await expect(page.getByRole('link', { name: 'Open WebUI' })).toHaveAttribute(
    'href',
    '/qbittorrent/'
  );
});
