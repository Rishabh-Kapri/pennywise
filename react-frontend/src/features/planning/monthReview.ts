import type { ExpectedTransaction } from '../owed/useExpectedPayments';

export type MonthLine = {
  id: string;
  name: string;
  group: string;
  opening: number;
  /** What the saved plan gave it. */
  original: number;
  /** What it had in the end, after every move. */
  final: number;
  spent: number;
  /** Below zero carries into the same category next month, once. */
  closing: number;
  cover?: { from: string | null; name: string; amount: number; leaves: number };
};
export type MonthReview = {
  month: string;
  hasPlan: boolean;
  reviewedAt?: string;
  readyToAssign: number;
  lines: MonthLine[];
};
export type MonthDetail = {
  changes: { at: string; amount: number; other: string; kind: string }[];
  transactions: ExpectedTransaction[];
};

export const overspentLines = (r: MonthReview) => r.lines.filter((l) => l.closing < 0);
/** Categories whose spending left the plan, the largest gap first. */
export function comparedLines(r: MonthReview): MonthLine[] {
  const gap = (l: MonthLine) => Math.abs(l.spent - planned(r, l));
  return [...r.lines].sort((a, b) => gap(b) - gap(a));
}
/** Spending power includes the opening balance. A saved plan freezes only
 * the assignment. Money needed to cover an old deficit isn't spendable. */
export const planned = (r: MonthReview, l: MonthLine) =>
  Math.max(0, Math.round((l.opening + (r.hasPlan ? l.original : l.final)) * 100) / 100);
export function monthTotals(r: MonthReview) {
  const sum = (of: (l: MonthLine) => number) => Math.round(r.lines.reduce((total, l) => total + of(l), 0) * 100) / 100;
  return { planned: sum((l) => planned(r, l)), final: sum((l) => l.final), spent: sum((l) => l.spent) };
}
/** What a change to an assignment was, in words. */
export function changeText(c: MonthDetail['changes'][number]): string {
  if (c.kind === 'UNDO') return 'Undone change';
  if (c.kind !== 'MOVE_MONEY') return 'Assigned';
  const other = c.other || 'Ready to Assign';
  return c.amount < 0 ? `Moved to ${other}` : `Moved from ${other}`;
}
