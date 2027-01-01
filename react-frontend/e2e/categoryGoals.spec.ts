import { expect, test } from '@playwright/test';
import { demo } from './support';

test('changing a weekly goal clears its old schedule, and a deleted goal stays deleted', async ({ page }) => {
  const api = await demo(page);
  const groceries = (await api.get('categories')).find((c: { name: string }) => c.name === 'Groceries');
  const category = await api.post('categories', {
    name: 'Classes ' + String(Date.now()).slice(-7),
    categoryGroupId: groceries.categoryGroupId,
  });
  const path = `categories/${category.id}/goal`;
  const goal = async () => (await api.get('categories')).find((c: { id: string }) => c.id === category.id).goal;

  const weekly = { type: 'NEED', cadence: 'weekly', day: 0, target: 123.45 };
  await api.put(path, weekly);
  expect(await goal()).toMatchObject(weekly);

  const monthly = { type: 'MF', target: 300 };
  await api.put(path, monthly);
  const changed = await goal();
  expect(changed).toMatchObject(monthly);
  expect(changed.day).toBeUndefined();
  expect(changed.cadence).toBeFalsy();

  expect((await api.send('DELETE', path)).ok()).toBe(true);
  expect(await goal()).toBeFalsy();
});
