import { expect, it } from 'vitest';
import { evaluateAmount } from './utils/expression';
import { addDays, addMonths } from './utils/date.utils';
import { monthTotals } from './features/budget/monthTotals';
import { payoffSchedule } from './features/loans/utils/payoffCalculator';
import { setPartAmount, signedParts, splitProblem, unassigned } from './features/transactions/split';

it('evaluates grouped rupee expressions with precedence', () => {
  expect(evaluateAmount('₹1,000 − (30 × 3 + 10) ÷ 2')).toBe(950);
});

it.each(['', '100/0', '12+', '(300', '5..3'])('rejects invalid amounts %j', input => {
  expect(evaluateAmount(input)).toBeNull();
});

it('uses carried balances and includes overspending only for the requested month', () => {
  const group = { name: 'Food', categories: [], collapsed: false, isSystem: false };
  const month = '2026-12';
  expect(monthTotals([
    { ...group, budgeted: { [month]: 100 }, activity: { [month]: -60 }, balance: { [month]: 55 } },
    { ...group, budgeted: {}, activity: { [month]: -20 }, balance: { [month]: -20, '2026-11': 500 } },
  ], month)).toEqual({ assigned: 100, activity: -80, available: 35 });
  expect(monthTotals([], month)).toEqual({ assigned: 0, activity: 0, available: 0 });
});

it('allocates every paise and restores the outflow sign', () => {
  const original = [{ categoryId: 'food', amount: 10 }, { categoryId: 'home', amount: 0 }];
  const parts = setPartAmount(-10, original, 0, 6.67);
  expect(original[0].amount).toBe(10);
  expect(unassigned(-10, parts)).toBe(0);
  expect(signedParts(-10, parts).map(p => p.amount)).toEqual([-6.67, -3.33]);
  expect(splitProblem(-10, parts)).toBeNull();
  expect(splitProblem(-9.99, parts)).toBeTruthy();
});

it('charges monthly interest on the outstanding principal and caps the last payment', () => {
  expect(payoffSchedule(1000, 12, 510).months).toEqual([
    { month: 1, balance: 500, interestPaid: 10 },
    { month: 2, balance: 0, interestPaid: 15 },
  ]);
  expect(payoffSchedule(1000, 12, 510, 500).interest).toBe(10);
  expect(payoffSchedule(1000, 0, 400).interest).toBe(0);
});

it('handles leap days and year boundaries in both directions', () => {
  expect(addDays('2024-02-28', 1)).toBe('2024-02-29');
  expect(addDays('2025-03-01', -1)).toBe('2025-02-28');
  expect(addMonths('2026-12', 1)).toBe('2027-01');
  expect(addMonths('2026-01', -1)).toBe('2025-12');
});
