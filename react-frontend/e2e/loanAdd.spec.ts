import { expect, test, type Page } from '@playwright/test';

async function fillLoan(page: Page, name: string) {
  await page.getByLabel('Account Name').fill(name);
  await page.getByLabel('Amount Borrowed (₹)').fill('100000');
  await page.getByLabel('Disbursed On').fill('2025-01-05');
  await page.getByLabel('First EMI Date').fill('2025-02-05');
  await page.getByLabel('Interest Rate at Start (%)').fill('12');
  await page.getByLabel('EMI at Start (₹)').fill('3000');
  await page.getByRole('button', { name: 'Create Loan' }).click();
  await expect(page.getByRole('heading', { name: 'Add Loan Account' })).toBeHidden();
}

test('loans can be added from Accounts and from a page that already has one', async ({ page }) => {
  await page.goto('/login');
  await page.getByRole('button', { name: 'Try Demo' }).click();
  await expect(page.getByRole('button', { name: 'Select active budget' })).toHaveText('Demo Budget');
  const suffix = Date.now();

  await page.goto('/accounts');
  await page.getByRole('button', { name: /new account|add account/i }).first().click();
  await page.getByRole('radio', { name: 'Loan or mortgage' }).click();
  await fillLoan(page, `First ${suffix}`);

  await page.goto('/settings?section=loans');
  await page.getByRole('button', { name: 'Add loan', exact: true }).click();
  await fillLoan(page, `Second ${suffix}`);
  // The new loan opens, calculated from its first day.
  await expect(page.getByRole('heading', { name: `Second ${suffix}` })).toBeVisible();
  await expect(page.getByText('5 Jan 2025 · start')).toBeVisible();
  await page.screenshot({ path: 'test-results/add-loan.png' });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: 'test-results/add-loan-phone.png' });
});
