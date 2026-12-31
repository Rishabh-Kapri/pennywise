import { test, expect } from '@playwright/test';
import { FEATURES } from '../src/features/home/features';

for (const width of [390, 1440]) {
  test('public navigation and legal links at ' + width + 'px', async ({ page }) => {
    await page.setViewportSize({ width, height: 860 });
    await page.goto('/');
    await expect(page.locator('main h1')).toBeVisible();
    for (const feature of FEATURES) {
      if (width === 390) await page.getByRole('button', { name: 'Open menu' }).click();
      const link = page.locator('header a[href="/features/' + feature.id + '"]:visible').first();
      await link.click();
      await expect(page.locator('main h1')).toHaveText(feature.title);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
      await page.goto('/');
    }
    for (const [href, heading] of [
      ['/privacy', 'Privacy Policy'],
      ['/terms', 'Terms and Conditions'],
    ]) {
      await page.locator('footer a[href="' + href + '"]').click();
      await expect(page.locator('h1')).toHaveText(heading);
      await expect(page.locator('a[href="/login"]')).toBeVisible();
      await page.goBack();
    }
  });
}
