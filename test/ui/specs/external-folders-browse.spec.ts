import { test, expect } from '@playwright/test';

// Settings > External Folders browses the host for a Host Path (#300). The
// listing is faked: the test stack has no host folders mounted.
test('Host Path can be picked by browsing', async ({ page }) => {
  const listings: Record<string, object> = {
    '/': { path: '/', parent: null, directories: ['mnt'] },
    '/mnt': { path: '/mnt', parent: '/', directories: ['disk'] },
  };
  await page.route('**/api/v1/settings/filesystem/browse**', async (route) => {
    const params = new URL(route.request().url()).searchParams;
    expect(params.get('root')).toBe('host');
    await route.fulfill({ json: listings[params.get('path') ?? '/'] });
  });
  await page.goto('/settings/external-folders');
  await page.getByRole('button', { name: 'Browse host folders' }).click();

  const select = page.getByRole('button', { name: 'Select This Folder' });
  await expect(select).toBeDisabled(); // "/" only lists the roots
  await expect(page.getByPlaceholder('New folder name')).toHaveCount(0);
  await page.getByRole('button', { name: 'mnt' }).click();
  await select.click();

  await expect(page.getByPlaceholder('/mnt/TB10a/movies')).toHaveValue('/mnt');
});
