import assert from 'node:assert/strict';
import { finish, test } from './harness.mts';
import * as rules from '../src/features/recurring/ruleForm.ts';
import type { RecurringTransaction } from '../src/features/recurring/types.ts';

const today = '2026-12-30';
const rule = (nextDate: string, endDate: string | null) => ({ mode: 'create', paused: false, nextDate, endDate }) as RecurringTransaction;

await test('a rule is due up to and on its end date', () => {
  assert.equal(rules.isDue(rule('2026-12-05', null), today), true);
  assert.equal(rules.isDue(rule('2026-10-05', '2026-10-05'), today), true);
  assert.equal(rules.isDue(rule('2027-01-05', null), today), false);
});

await test('a finished rule is not due', () => {
  assert.equal(rules.isDue(rule('2026-11-05', '2026-10-05'), today), false);
});

await test('only a next date past the end finishes a rule', () => {
  assert.equal(rules.isFinished(rule('2026-11-05', '2026-10-05')), true);
  assert.equal(rules.isFinished(rule('2026-10-05', '2026-10-05')), false);
  assert.equal(rules.isFinished(rule('2026-10-05', null)), false);
});

finish();
