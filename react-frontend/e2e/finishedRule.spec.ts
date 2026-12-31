import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test.use({ viewport: { width: 1440, height: 980 } });

test('a finished schedule is not due and offers no pause', async ({ page }) => {
  const api = await demo(page);
  const stamp = Date.now();
  const payee = await api.post('payees', { name: `Course desk ${stamp}` });
  const base = { accountId: api.checking.id, payeeId: payee.id, amount: -500, frequency: 'MONTHLY', intervalCount: 1, mode: 'create' };
  const finished = await api.post('recurring-transactions', { ...base, name: `Course fees ${stamp}`, nextDate: day(3, 5), endDate: day(2, 5) });
  await api.post('recurring-transactions/run', {}); // also clears what other specs left due
  const today = day(0, new Date().getDate());
  const lastDay = await api.post('recurring-transactions', { ...base, name: `Locker rent ${stamp}`, nextDate: today, endDate: today });

  await page.goto('/settings?section=recurring');
  const rule = (name: string) => page.getByRole('listitem').filter({ hasText: name });
  await expect(rule(lastDay.name)).toBeVisible();
  await page.screenshot({ path: 'test-results/finished-rule.png' });
  // The end date itself still counts.
  await expect(rule(lastDay.name).getByText('Due', { exact: true })).toBeVisible();
  await expect(rule(lastDay.name).getByRole('button', { name: 'Pause rule' })).toBeVisible();
  await expect(rule(finished.name).getByText('Due', { exact: true })).toBeHidden();
  await expect(rule(finished.name).getByText('Finished', { exact: true })).toBeVisible();
  await expect(rule(finished.name)).not.toContainText('next');
  await expect(rule(finished.name).getByRole('button', { name: 'Pause rule' })).toBeHidden();
  await expect(rule(finished.name).getByRole('button', { name: 'Delete rule' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Run due (1)', exact: true })).toBeVisible();

  // Other details can change without extending it.
  await rule(finished.name).getByRole('button', { name: 'Edit rule' }).click();
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill(`Old course ${stamp}`);
  await page.getByRole('button', { name: 'Save changes' }).click();
  await expect(rule(`Old course ${stamp}`).getByText('Finished', { exact: true })).toBeVisible();
  for (const { id } of [finished, lastDay]) await api.send('DELETE', `recurring-transactions/${id}`);
});

test('a finished schedule keeps its dates, but wrong new ones are refused', async ({ page }) => {
  const api = await demo(page);
  const payee = await api.post('payees', { name: `Course desk ${Date.now()}` });
  const draft = {
    name: 'Course fees', accountId: api.checking.id, payeeId: payee.id, amount: -500, frequency: 'MONTHLY', intervalCount: 1, mode: 'create',
    nextDate: day(3, 5), endDate: day(2, 5), paused: false,
  };
  const { id } = await api.post('recurring-transactions', draft);
  await api.post('recurring-transactions/run', {});
  const saved = (await api.get('recurring-transactions')).find((r: { id: string }) => r.id === id);
  expect(saved).toMatchObject({ nextDate: day(1, 5), endDate: day(2, 5) });
  const kept = { ...draft, nextDate: saved.nextDate };
  const answers: Record<string, number> = {};
  const change = async (what: string, data: object) => {
    const answer = await api.send('PATCH', `recurring-transactions/${id}`, { ...kept, ...data });
    console.log(what, answer.status(), answer.ok() ? '' : await answer.text());
    answers[what] = answer.status();
  };
  await change('pause', { paused: true });
  await change('resume', { paused: false });
  await change('another end before the next date', { endDate: day(2, 6) });
  await change('another next date after the end', { nextDate: day(1, 6) });
  await change('extend', { endDate: day(-6, 5), paused: true });
  await change('end an unfinished rule before its next date', {});
  expect(answers).toEqual({
    pause: 200, resume: 200, 'another end before the next date': 400, 'another next date after the end': 400,
    extend: 200, 'end an unfinished rule before its next date': 400,
  });
  expect((await api.send('POST', 'recurring-transactions', kept)).status()).toBe(400);
  await api.send('DELETE', `recurring-transactions/${id}`);
});
