import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('a saved plan refuses a stale save, and undoing a move keeps the original', async ({ page }) => {
  const api = await demo(page);
  const groceries = (await api.get('categories')).find((c: { name: string }) => c.name === 'Groceries');
  const category = await api.post('categories', {
    name: 'Transport ' + String(Date.now()).slice(-7),
    categoryGroupId: groceries.categoryGroupId,
  });
  const month = day(0).slice(0, 7);
  const path = 'audit/plans/' + month;
  const move = (amountMinor: number) => api.post('categories/move', { month, amountMinor, to: category.id });
  const line = async () => (await api.get(path)).lines.find((l: { name: string }) => l.name === category.name);

  await move(12345);
  const { revision } = await api.get(path);
  expect((await api.post(path, { revision })).revision).toBe(revision + 1);
  expect((await api.send('POST', path, { revision })).status()).toBe(409);

  const { operationId } = await move(3500);
  expect(await line()).toMatchObject({ original: 123.45, current: 158.45 });
  const legs: { transactionId?: string; categoryId?: string; version: number }[] = await api.get(`audit/${operationId}/preview`);
  const versions = Object.fromEntries(legs.map((l) => [l.transactionId ?? l.categoryId, l.version]));
  await api.post(`audit/${operationId}/undo`, { versions });
  expect(await line()).toMatchObject({ original: 123.45, current: 123.45 });
});

test('marking a month reviewed saves the date and leaves its totals alone', async ({ page }) => {
  const api = await demo(page);
  const path = 'planning/months/' + day(1).slice(0, 7);
  const before = await api.get(path);
  await api.put(path + '/reviewed', {});
  const after = await api.get(path);
  expect(after.reviewedAt).toBeTruthy();
  expect(after.lines).toEqual(before.lines);
});
