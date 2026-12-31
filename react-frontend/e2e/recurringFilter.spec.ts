import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test.use({ viewport: { width: 1440, height: 980 } });

for (const how of ['deleted', 'edited into an ordinary rule'] as const) {
  test(`the other rules come back when the last subscription is ${how}`, async ({ page }) => {
    const api = await demo(page);
    // Another spec's subscription would keep the filter up.
    for (const left of await api.get('recurring-transactions')) {
      if (left.subscription) await api.send('DELETE', `recurring-transactions/${left.id}`);
    }
    const stamp = Date.now();
    const payee = await api.post('payees', { name: `Paper Shop ${stamp}` });
    const add = (name: string, subscription: boolean) =>
      api.post('recurring-transactions', {
        name, subscription, accountId: api.checking.id, payeeId: payee.id, amount: -250,
        frequency: 'MONTHLY', intervalCount: 1, nextDate: day(-1, 9), mode: 'track',
      });
    const other = `School fees ${stamp}`;
    const paper = `Daily paper ${stamp}`;
    const made = [await add(other, false), await add(paper, true)];

    await page.goto('/settings?section=recurring');
    const rule = (name: string) => page.getByRole('listitem').filter({ hasText: name });
    const filter = page.getByRole('button', { name: /^Subscriptions/ });
    await filter.click();
    await expect(rule(other)).toBeHidden();

    if (how === 'deleted') {
      await rule(paper).getByRole('button', { name: 'Delete rule' }).click();
      await rule(paper).getByRole('button', { name: 'Delete?', exact: true }).click();
      await expect(rule(paper)).toHaveCount(0);
    } else {
      await rule(paper).getByRole('button', { name: 'Edit rule' }).click();
      await page.getByRole('checkbox', { name: 'Subscription' }).uncheck();
      await page.getByRole('button', { name: 'Save changes' }).click();
    }
    await expect(filter).toBeHidden();
    await page.screenshot({ path: `test-results/last-subscription-${how.split(' ')[0]}.png` });
    await expect(rule(other)).toBeVisible();

    // It is really back on All: a new subscription doesn't bring the filter back on.
    made.push(await add(`Weekly paper ${stamp}`, true));
    await page.getByRole('button', { name: /^Run due/ }).click();
    await expect(filter).toBeVisible();
    await expect(rule(other)).toBeVisible();
    for (const { id } of made) await api.send('DELETE', `recurring-transactions/${id}`);
  });
}
