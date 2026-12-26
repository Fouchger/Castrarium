import { test, expect } from '@playwright/test';

// Behaviour checks for the frontend defects in #292.

test.describe('phone', () => {
  test.use({ viewport: { width: 375, height: 812 } });

  test('the More menu reaches pages the bottom bar does not hold', async ({ page }) => {
    await page.goto('/');
    await page.getByRole('button', { name: 'More' }).click();
    const panel = page.locator('#mobile-menu-panel');
    await expect(panel.getByRole('link', { name: 'Calendar' }).first()).toBeVisible();
    await panel.getByRole('link', { name: 'Blocklist' }).click();
    await expect(page).toHaveURL(/\/blocklist/);
    await expect(panel).toHaveCount(0);
  });
});

test.describe('east of UTC', () => {
  test.use({ timezoneId: 'Pacific/Auckland' });

  test('the calendar shows an event on its own day', async ({ page }) => {
    const now = new Date();
    const date = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-15`;
    await page.route('**/api/v1/calendar', (route) =>
      route.fulfill({
        json: [{ movieId: 1, title: 'Mid-month film', type: 'digital', date, hasFile: false }],
      })
    );
    await page.goto('/calendar');
    const event = page.getByText('Mid-month film');
    await expect(event).toBeVisible();
    // The day cell's text starts with its day number.
    const cell = event.locator('xpath=ancestor::div[contains(@class,"min-h-[6rem]")]');
    await expect(cell).toHaveText(/^15\D/);
  });
});

test('removing a library movie asks first', async ({ page }) => {
  let deletes = 0;
  await page.route('**/api/v1/movies', (route) =>
    route.fulfill({
      json: [{ id: 7, tmdbId: 1, title: 'Keep Me', year: 2000, monitored: true, hasFile: false, qualityProfileId: 1 }],
    })
  );
  await page.route('**/api/v1/movies/7', (route) => {
    deletes++;
    return route.fulfill({ status: 204 });
  });
  await page.goto('/movies');
  await page.getByText('Keep Me (2000)').hover();
  await page.getByTitle('Remove').click();
  await expect(page.getByText('Remove Keep Me?')).toBeVisible();
  expect(deletes).toBe(0);
  await page.getByRole('button', { name: 'Cancel' }).click();
  expect(deletes).toBe(0);
});

test('a detail page stays dark in the light theme', async ({ page }) => {
  await page.route('**/api/v1/settings/public', async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), theme: 'light' } });
  });
  await page.goto('/movie/10378');
  await expect(page.locator('html')).not.toHaveClass(/\bdark\b/);
  await expect(page.locator('.detail-page')).toHaveCSS('background-color', 'rgb(17, 24, 39)');
});

test.describe('signed out', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test('the password reset pages exist', async ({ page }) => {
    await page.goto('/resetpassword');
    await page.getByLabel('Email Address').fill('nobody@example.test');
    await page.getByRole('button', { name: 'Email Recovery Link' }).click();
    await expect(page.getByText('if it is associated with a valid user')).toBeVisible();

    await page.goto('/resetpassword/not-a-real-token');
    await expect(page.getByLabel('Confirm Password')).toBeVisible();
  });
});

// These screens open a Modal; without a Transition around it the page crashed.
for (const [path, button] of [['/movies', 'Add Movie'], ['/series', 'Add Series']]) {
  test(`${path}: ${button} opens`, async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (error) => errors.push(error.message));
    await page.goto(path);
    await page.getByRole('button', { name: button }).click();
    await expect(page.getByTestId('modal-title')).toBeVisible();
    expect(errors).toEqual([]);
  });
}
