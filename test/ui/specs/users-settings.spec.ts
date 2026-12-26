import { test, expect } from '@playwright/test';

// Settings > Users: the sign-in policy saves, and stays saved after a reload.
test('sign-in settings can be changed and saved', async ({ page }) => {
  await page.goto('/settings/users');
  const newPlex = page.locator('#newPlexLogin');
  await expect(newPlex).toBeVisible();
  const before = await newPlex.isChecked();

  const save = async () => {
    const saved = page.waitForResponse(
      (r) => r.url().endsWith('/api/v1/settings/users') && r.ok()
    );
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await saved;
  };

  await newPlex.click();
  await save();
  await page.reload();
  await expect(newPlex).toBeChecked({ checked: !before });

  // Leave the setting as it was for the other specs.
  await newPlex.click();
  await save();
});

test('at least one sign-in method must stay enabled', async ({ page }) => {
  await page.goto('/settings/users');
  await page.locator('#localLogin').uncheck();
  await page.locator('#mediaServerLogin').uncheck();
  await expect(
    page.getByText('At least one authentication method must be selected.')
  ).toBeVisible();
  await expect(page.getByRole('button', { name: 'Save Changes' })).toBeDisabled();
});
