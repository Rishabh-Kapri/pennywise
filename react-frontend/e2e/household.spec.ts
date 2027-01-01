import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('setting an account owner needs consent and keeps a payer chosen by hand', async ({ page }) => {
  const api = await demo(page);
  const stamp = String(Date.now()).slice(-7);
  const name = 'Partner ' + stamp;
  const account = await api.post('accounts', { name: 'Family wallet ' + stamp, type: 'checking' });
  const payee = await api.post('payees', { name: 'Breakfast ' + stamp });
  const created = await api.post('transactions', { accountId: account.id, payeeId: payee.id, amount: -115, date: day(0) });
  const payer = 'household/transactions/' + (created.id ?? created[0].id);
  await api.post('household/people', { name });
  const person = (await api.get('household')).people.find((p: { name: string }) => p.name === name);

  const owners = (version: number, ids: string[], confirmBackfill = true) =>
    api.send('POST', 'household/owners', { accounts: [{ accountId: account.id, version, owners: ids }], confirmBackfill });
  const attribution = async () => (await api.get(payer)).attribution;

  expect((await owners(0, [person.id], false)).status()).toBe(400);
  expect((await owners(0, [person.id])).ok()).toBe(true);
  const filled = await attribution();
  expect(filled.personId).toBe(person.id);
  expect((await owners(0, [])).status(), 'an old version is refused').toBe(409);

  const joint = { version: filled.version, type: 'JOINT', personId: null };
  await api.post(payer, joint);
  expect((await api.send('POST', payer, joint)).status(), 'the same answer twice is refused').toBe(409);
  expect((await owners(1, [])).ok()).toBe(true);
  expect((await attribution()).type).toBe('JOINT');
});

test('document sharing can be switched and switched back', async ({ page }) => {
  const api = await demo(page);
  const original = (await api.get('document-sharing')).shared;
  expect(typeof original).toBe('boolean');
  for (const shared of [!original, original]) {
    await api.put('document-sharing', { shared });
    expect((await api.get('document-sharing')).shared).toBe(shared);
  }
});

test('a budget has one owner and starts with no invites', async ({ page }) => {
  const api = await demo(page);
  const members = await api.get('budget-members');
  expect(members.filter((m: { role: string }) => m.role === 'owner')).toHaveLength(1);
  for (const path of ['budget-invites', 'invites']) expect((await api.get(path)) ?? []).toHaveLength(0);
});
