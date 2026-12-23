import { expect, test, type Page } from '@playwright/test';

async function fillLoan(page: Page, name: string) {
  await page.getByLabel('Name', { exact: true }).fill(name);
  await page.getByLabel('Loan account number').fill('LN-00123456789');
  await page.getByLabel('Amount borrowed (₹)').fill('100000');
  await page.getByLabel('Disbursed on').fill('2025-01-05');
  await page.getByLabel('First EMI on').fill('2025-02-05');
  await page.getByLabel('Interest rate (%)').fill('12');
  await page.getByLabel('EMI (₹)').fill('3000');
  await page.getByRole('dialog').getByRole('button', { name: 'Add loan', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Add a loan' })).toBeHidden();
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
  await page.getByRole('button', { name: 'Add a loan', exact: true }).click();
  await fillLoan(page, `Second ${suffix}`);
  // The new loan opens, calculated from its first day.
  await expect(page.getByRole('heading', { name: `Second ${suffix}` })).toBeVisible();
  await expect(page.getByText('Start of the loan')).toBeVisible();
  // The number is saved, and hidden until asked for.
  await expect(page.getByText('•••• 6789')).toBeVisible();
  await page.getByRole('button', { name: 'Show', exact: true }).click();
  await expect(page.getByText('LN-00123456789')).toBeVisible();
  await page.screenshot({ path: 'test-results/add-loan.png' });

  // A lender that counts interest by calendar month: the check finds it and one click closes the gap.
  const lender = page.getByRole('region', { name: 'Check with your lender' });
  const compare = async (amount: number) => {
    const saved = page.waitForResponse((r) => r.url().endsWith('/balance-checks') && r.request().method() === 'GET' && r.ok());
    await lender.getByLabel('Statement date').fill('2025-12-31');
    await lender.getByLabel('Principal ₹').fill(String(amount));
    await lender.getByRole('button', { name: 'Compare' }).click();
    return (await (await saved).json()) as { otherCycle: number }[];
  };
  const first = await compare(90000);
  await expect(lender.getByRole('button', { name: 'Count it that way' })).toBeHidden();
  await compare(first[0].otherCycle);
  await expect(lender.getByText('too high')).toBeVisible();
  await page.screenshot({ path: 'test-results/loan-cycle.png' });
  await lender.getByRole('button', { name: 'Count it that way' }).click();
  await expect(lender.getByText('Matches', { exact: true })).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: 'test-results/add-loan-phone.png' });
});
