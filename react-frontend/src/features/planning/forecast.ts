export type PlanItem = {
  date: string;
  accountId: string;
  toAccountId?: string;
  categoryId?: string;
  name: string;
  /** Negative when it leaves the account. */
  amount: number;
  kind: 'bill' | 'rule' | 'card' | 'loan' | 'emi' | 'income' | 'owed' | 'posted' | 'whatif';
  estimated?: boolean;
  late?: boolean;
  assumed?: boolean;
  /** Set on a one-off payment someone planned by hand. */
  billId?: string;
};
export type Shortfall = {
  date: string;
  balance: number;
  amount: number;
  nextIncome?: string;
  items: PlanItem[];
  transfer?: { fromId: string; from: string; amount: number; by: string };
};
export type AccountForecast = {
  id: string;
  name: string;
  balance: number;
  minimum: number;
  /** At the end of each day, from today. */
  balances: number[];
  lowest: number;
  lowestOn: string;
  short?: Shortfall;
};
export type Forecast = {
  from: string;
  until: string;
  accounts: AccountForecast[];
  items: PlanItem[];
  idle: { spare: number; reserved: number; due: number; amount: number };
  everydayPerDay: number;
  everyday: boolean;
  notes: string[];
};
export type MonthPreview = {
  month: string;
  /** Expected only. It's never part of Ready to Assign. */
  income: number;
  assigned: number;
  needed: number;
  toAssign: number;
  lines: { id?: string; name: string; needed: number; overspent?: number; assigned: number; why: 'target' | 'commitment' | 'usual' }[];
};
export type MonthPreviews = { readyToAssign: number; months: MonthPreview[] };

export const RANGES = [
  { value: '30', label: '30 days' },
  { value: '60', label: '60 days' },
  { value: '90', label: '90 days' },
] as const;
export type Range = (typeof RANGES)[number]['value'];
export const ALL = 'all';

/** The account worth looking at first: the one that runs short soonest. */
export function firstAccount(f: Forecast): string {
  const short = f.accounts.filter((a) => a.short).sort((a, b) => a.short!.date.localeCompare(b.short!.date));
  return short[0]?.id ?? ALL;
}
/** How the idle amount comes about, in words. */
export function idleText(f: Forecast, days: string, money: (v: number) => string): string {
  const { spare, reserved, due, amount } = f.idle;
  const held = [
    reserved > 0 && `${money(reserved)} is set aside in categories`,
    due > 0 && `${money(due)} is needed for accounts that run short or cards with no due date`,
  ].filter(Boolean);
  return `${amount > 0 ? `About ${money(amount)} looks idle for the next ${days} days` : 'Nothing looks idle'}. Your accounts keep ${money(spare)} above their minimums throughout${held.length ? `, but ${held.join(' and ')}` : ''}.`;
}
/** End-of-day balances of one account, or of all of them together. */
export function balancesOf(f: Forecast, account: string): number[] {
  const of = f.accounts.filter((a) => account === ALL || a.id === account);
  return (of[0]?.balances ?? []).map((_, day) => of.reduce((sum, a) => sum + a.balances[day], 0));
}
/** What moves on an account, seen from it: a transfer arrives with a plus. */
export function itemsOf(f: Forecast, account: string): PlanItem[] {
  if (account === ALL) return f.items;
  return f.items.flatMap((i) =>
    i.accountId === account ? [i] : i.toAccountId === account ? [{ ...i, amount: -i.amount }] : [],
  );
}
/** What isn't certain about an expected movement, in words. */
export function itemNote(i: PlanItem): string {
  return [
    i.late && 'not seen yet',
    i.kind === 'posted' && 'already entered',
    i.estimated && 'estimate',
    i.assumed && 'account assumed',
    i.toAccountId && 'transfer',
    i.billId && 'one-off',
  ]
    .filter(Boolean)
    .join(' · ');
}
export const whyText = { target: 'Target', commitment: 'Expected payments', usual: 'Usual spending' } as const;
/** Income expected so far less what the months so far still need. */
export function runningLeft(p: MonthPreviews): number[] {
  let left = p.readyToAssign;
  return p.months.map((m) => (left += m.income - m.toAssign));
}
