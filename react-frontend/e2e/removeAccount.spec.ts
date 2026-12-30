import { expect, test } from '@playwright/test';

test('an account in use shows what uses it; an unused one can be deleted', async ({ page }) => {
  await page.goto('/login');
  await page.getByRole('button', { name: 'Try Demo' }).click();
  await expect(page.getByRole('button', { name: 'Select active budget' })).toHaveText('Demo Budget');

  await page.goto('/accounts');
  await page.getByRole('button', { name: /^Edit / }).click();
  await page.getByRole('button', { name: 'Delete account…' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('region', { name: 'Transactions', exact: true }).getByRole('listitem').first()).toBeVisible();
  await expect(dialog.getByRole('button', { name: 'Delete account' })).toBeDisabled();
  await page.screenshot({ path: 'test-results/delete-account-in-use.png', animations: 'disabled' });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: 'test-results/delete-account-in-use-phone.png', animations: 'disabled' });
  await page.setViewportSize({ width: 1280, height: 800 });
  await dialog.getByRole('button', { name: 'Back' }).click();
  await dialog.getByRole('button', { name: 'Delete account…' }).scrollIntoViewIfNeeded();
  await page.screenshot({ path: 'test-results/delete-account-edit.png', animations: 'disabled' });
  await dialog.getByRole('button', { name: 'Cancel' }).click();

  const name = `Mistake ${Date.now()}`;
  await page.getByRole('button', { name: 'New account' }).click();
  await page.getByLabel('Name', { exact: true }).fill(name);
  await page.getByLabel('Balance before this date').fill('2500');
  await page.getByRole('button', { name: 'Create account' }).click();
  await page.getByRole('button', { name: `Edit ${name}` }).click();
  await page.getByRole('button', { name: 'Delete account…' }).click();
  await expect(dialog.getByText(/Ready to Assign changes by/)).toContainText('2,500');
  await page.screenshot({ path: 'test-results/delete-account-unused.png', animations: 'disabled' });
  await dialog.getByRole('button', { name: 'Delete account' }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('button', { name })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Accounts', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: /^Edit / })).toBeVisible();
  await expect(page.getByRole('button', { name })).toHaveCount(0);
});
