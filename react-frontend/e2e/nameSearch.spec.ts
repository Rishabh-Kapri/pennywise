import { expect, test } from '@playwright/test';
import { demo } from './support';

test('a new account, category, payee and tag are found by name', async ({ page }) => {
  const api = await demo(page);
  const unique = (name: string) => `${name} ${String(Date.now()).slice(-7)}`;
  const groceries = (await api.get('categories')).find((c: { name: string }) => c.name === 'Groceries');
  const made: Record<string, { id: string; name: string }> = {
    accounts: await api.post('accounts', { name: unique('Coin box'), type: 'checking' }),
    categories: await api.post('categories', { name: unique('Bus fare'), categoryGroupId: groceries.categoryGroupId }),
    payees: await api.post('payees', { name: unique('Pickup') }),
    tags: await api.post('tags', { name: unique('City'), color: '#AB2457' }),
  };
  for (const [path, item] of Object.entries(made)) {
    const found = await api.get(`${path}/search?name=${encodeURIComponent(item.name)}`);
    expect.soft((found ?? []).map((f: { id: string }) => f.id), path).toContain(item.id);
  }
});
