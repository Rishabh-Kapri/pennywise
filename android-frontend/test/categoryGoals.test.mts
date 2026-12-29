import assert from 'node:assert';
import { finish, test } from './harness.mts';
import { draftFields, draftFrom, goalFrom } from '../src/features/category/goals/goalDraft.ts';
import { getGoalProgress, nextDueMonth, weekdayCount } from '../src/features/category/goals/goalProgress.ts';
import type { Category, CategoryGoal } from '../src/features/category/types.ts';

const category = (goal: CategoryGoal, figures: { budgeted?: number; activity?: number; balance?: number } = {}): Category => ({
  budgetId: 'b',
  categoryGroupId: 'g',
  name: 'Rent',
  goal,
  budgeted: { '2026-12': figures.budgeted ?? 0 },
  activity: { '2026-12': figures.activity ?? 0 },
  balance: { '2026-12': figures.balance ?? 0 }
});

await test('a monthly need asks for its target and counts what is assigned', async () => {
  const goal: CategoryGoal = { type: 'NEED', target: 20000, cadence: 'monthly', needsWholeAmount: false, creationMonth: '2026-01' };
  const progress = getGoalProgress(category(goal, { budgeted: 5000, balance: 5000 }), '2026-12');
  assert.equal(progress?.needed, 20000);
  assert.equal(progress?.underfunded, 15000);
  assert.equal(progress?.status, 'underfunded');
});

await test('a target is silent before its creation month and snoozed in its snoozed month', async () => {
  const goal: CategoryGoal = { type: 'MF', target: 1000, needsWholeAmount: false, creationMonth: '2027-01' };
  assert.equal(getGoalProgress(category(goal), '2026-12'), null);
  const snoozed = { ...goal, creationMonth: '2026-01', snoozedMonth: '2026-12' };
  assert.equal(getGoalProgress(category(snoozed), '2026-12')?.status, 'snoozed');
});

await test('money that came straight in counts toward a savings target, also once it has moved on', async () => {
  const goal: CategoryGoal = { type: 'MF', target: 48750, needsWholeAmount: false, creationMonth: '2026-12' };
  const got = { ...category(goal, { activity: 10000, balance: 10000 }), received: { '2026-12': 10000 } };
  assert.equal(getGoalProgress(got, '2026-12')?.underfunded, 38750);
  const moved = { ...category(goal, { budgeted: 38750, activity: -38750, balance: 0 }), received: { '2026-12': 10000 } };
  assert.equal(getGoalProgress(moved, '2026-12')?.status, 'funded');
  const dated: CategoryGoal = { ...goal, type: 'TBD', target: 12000, targetMonth: '2027-02' };
  assert.equal(getGoalProgress({ ...got, goal: dated }, '2026-12')?.underfunded, 0);
});

await test('repeating targets find their next due month', async () => {
  const yearly: CategoryGoal = { type: 'NEED', target: 12000, cadence: 'yearly', targetMonth: '2026-03', needsWholeAmount: false, creationMonth: '2026-01' };
  assert.equal(nextDueMonth(yearly, '2026-12'), '2027-03');
  assert.equal(weekdayCount('2026-12', 2), 5); // Tuesdays in December 2026
});

await test('the editor round-trips a goal and rejects bad input', async () => {
  const goal: CategoryGoal = {
    type: 'NEED',
    target: 3000,
    cadence: 'monthly',
    cadenceFrequency: 3,
    targetMonth: '2027-02',
    day: 15,
    needsWholeAmount: false,
    creationMonth: '2026-05'
  };
  const draft = draftFrom(goal, '2026-12');
  assert.equal(draft.schedule, 'everyN');
  assert.deepEqual(goalFrom(draft, goal, '2026-12'), { ...goal, snoozedMonth: undefined });
  assert.equal(draftFields(draft).needsMonth, true);
  assert.equal(typeof goalFrom({ ...draft, target: 0 }, goal, '2026-12'), 'string');
  assert.equal(typeof goalFrom({ ...draft, every: '1' }, goal, '2026-12'), 'string');
  const fresh = goalFrom({ ...draftFrom(null, '2026-12'), target: 500 }, null, '2026-12');
  assert.deepEqual(fresh, { type: 'NEED', target: 500, cadence: 'monthly', needsWholeAmount: true, creationMonth: '2026-12', snoozedMonth: undefined });
});

finish();
