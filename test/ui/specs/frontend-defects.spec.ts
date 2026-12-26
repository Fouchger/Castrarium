import { test, expect } from '@playwright/test';

// Behaviour checks for the frontend defects in #292.

test.describe('phone', () => {
  test.use({ viewport: { width: 375, height: 812 } });

  test('the sidebar, with every page, can be opened', async ({ page }) => {
    await page.goto('/');
    await page.getByRole('button', { name: 'Open sidebar' }).click();
    // Blocklist is inside a group that starts collapsed (#324).
    await page.getByRole('button', { name: 'Discover & Request' }).first().click();
    await expect(page.getByRole('link', { name: 'Blocklist' }).first()).toBeVisible();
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
  await expect(page.getByTestId('modal-title').first()).toHaveText('Remove Movie');
  await expect(page.getByText('Keep Me', { exact: true })).toBeVisible();
  expect(deletes).toBe(0);
  await page.getByRole('button', { name: 'Cancel' }).click();
  expect(deletes).toBe(0);
});

test('a saved light theme is applied before the app loads', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('theme', 'light'));
  await page.route('**/_next/**/*.js', (route) => route.abort());
  await page.goto('/');
  await expect(page.locator('html')).not.toHaveClass(/\bdark\b/);
});

test.describe('signed out', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test('the password reset pages exist', async ({ page }) => {
    await page.goto('/resetpassword');
    await page.getByLabel('Email Address').fill('nobody@example.test');
    await page.getByRole('button', { name: 'Email Reset Link' }).click();
    await expect(page.getByText('If that address matches an account')).toBeVisible();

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
    await expect(page.getByTestId('modal-title').first()).toBeVisible();
    expect(errors).toEqual([]);
  });
}
