import { expect, test, type Page, type Route } from '@playwright/test';
import { demo } from './support';

const SECOND = '00000000-0000-4000-8000-000000000002';

async function switchTo(page: Page, name: string) {
  await page.getByRole('button', { name: 'Select active budget' }).click();
  await page.getByRole('option', { name }).click();
}

const lists = [
  {
    section: 'bills',
    url: /\/api\/bills$/,
    row: (party: string) => ({ id: party, party, dueDate: '2030-01-05', amount: 900, estimated: false, autopay: false, status: 'upcoming' }),
  },
  {
    section: 'owed',
    url: /\/api\/expected-payments$/,
    row: (party: string) => ({ id: party, kind: 'lent', party, amount: 900, received: 0, status: 'waiting', matches: [] }),
  },
];

for (const { section, url, row } of lists) {
  test(`${section}: switching budget leaves nothing of the last one`, async ({ page }) => {
    // The demo account can't create a budget, so a second one is added to the list.
    await page.route(/\/api\/budgets(\/.*)?$/, async (route) => {
      if (route.request().method() !== 'GET') return route.fulfill({ json: {} });
      const response = await route.fetch();
      const budgets = await response.json();
      return route.fulfill({ response, json: [...budgets, { ...budgets[0], id: SECOND, name: 'Second Budget', isSelected: false }] });
    });
    // The bills page loads these with its list; the API refuses them for a made-up budget.
    await page.route(/\/api\/bills\/(suggestions|cards)$/, (route) => route.fulfill({ json: [] }));
    let hold = false;
    const held: Route[] = [];
    await page.route(url, async (route) => {
      const second = route.request().headers()['x-budget-id'] === SECOND;
      if (!second && hold) held.push(route);
      else await route.fulfill({ json: [row(second ? 'Second landlord' : 'First landlord')] });
    });
    await demo(page);
    await page.goto(`/settings?section=${section}`);
    const first = page.getByText('First landlord');
    const second = page.getByText('Second landlord');
    await expect(first.first()).toBeVisible();

    await switchTo(page, 'Second Budget');
    await expect(second.first()).toBeVisible();
    await expect(first).toHaveCount(0);

    // An answer for the first budget that arrives after the switch is ignored.
    hold = true;
    await switchTo(page, 'Demo Budget');
    await expect.poll(() => held.length).toBeGreaterThan(0);
    await expect(second).toHaveCount(0);
    await switchTo(page, 'Second Budget');
    await expect(second.first()).toBeVisible();
    const late = page.waitForResponse((r) => url.test(r.url()) && r.request().headers()['x-budget-id'] !== SECOND);
    await Promise.all(held.map((route) => route.fulfill({ json: [row('First landlord')] }).catch(() => {})));
    await late;
    await page.waitForTimeout(300);
    await expect(second.first()).toBeVisible();
    await expect(first).toHaveCount(0);
  });
}
