export type GoalKind = 'emergency' | 'loan' | 'spend';
export type Target = { type: string; target: number; targetMonth?: string; creationMonth?: string };
export type GoalInput = {
  name: string;
  description?: string;
  kind: GoalKind;
  /** The total to reach. An emergency fund without one covers `months` of expenses. */
  amount?: number;
  accounts: { accountId: string }[];
  /** YYYY-MM, or empty when there's none. */
  deadline?: string;
  months?: number;
  scope?: 'usual' | 'essentials';
  expenses: string[];
  loanId?: string | null;
  startMonth?: string;
  funds: { categoryId: string; target?: number }[];
};
export type Goal = Omit<GoalInput, 'accounts' | 'funds'> & {
  id: string;
  accounts: { accountId: string; name: string; balance: number }[];
  funds: { categoryId: string; target?: number; spent: number; name: string; available: number }[];
  /** False when an account inside the budget holds the money its categories stand for. */
  categoriesCount: boolean;
  target: number;
  saved: number;
  spent: number;
  remaining: number;
  /** What each month until the deadline has to add. */
  monthly: number;
  /** What is set to be added now. */
  planned: number;
  projected?: string;
  onTrack: boolean;
  done: boolean;
  baseline?: number;
  covered?: number;
  /** An amount to set aside each month, when no category is linked to give a target to. */
  suggested?: number;
  cameFrom?: string;
  changes: { categoryId: string; name: string; from?: Target; to: Target }[];
};
export type Goals = { goals: Goal[]; asks: number; leaves: number };
export type GoalOptions = {
  accounts: { id: string; name: string; balance: number; inBudget: boolean; goalId?: string; goal?: string }[];
  categories: { id: string; name: string; group: string; available: number; usual: number; goalId?: string; goal?: string }[];
  loans: { id: string; name: string; balance: number; emi: number; payoff?: string }[];
  loanPayments: number;
};

export const KINDS = [
  { value: 'emergency', label: 'Emergency fund' },
  { value: 'loan', label: 'Pay off a loan' },
  { value: 'spend', label: 'Save for something' },
] as const;

type Say = { money: (v: number) => string; month: (key: string) => string };

/** Where a goal stands, in its own terms. */
export function goalHeadline(g: Goal, { money, month }: Say): string {
  if (g.kind === 'loan') {
    if (g.done) return 'Paid off';
    return g.projected ? `Ends ${month(g.projected)}, goal ${month(g.deadline!)}` : 'Payments don’t cover the interest';
  }
  if (g.kind === 'emergency' && !g.amount) return `${g.covered ?? 0} of ${g.months} months covered`;
  return `${money(g.saved + g.spent)} of ${money(g.target)}`;
}
/** Where the money is, and what goes in. */
export function goalRows(g: Goal): { label: string; value: number }[] {
  if (g.kind === 'loan') return [];
  const rows = g.accounts.map((a) => ({ label: a.name, value: a.balance }));
  if (g.categoriesCount) rows.push(...g.funds.map((f) => ({ label: g.accounts.length ? `Waiting in ${f.name}` : f.name, value: Math.max(f.available, 0) })));
  if (g.spent > 0) rows.push({ label: 'Spent', value: g.spent });
  if (g.done) return rows;
  if (g.planned > 0) rows.push({ label: 'Going in each month', value: g.planned });
  if (g.deadline) rows.push({ label: 'Needed each month', value: g.monthly });
  return rows;
}
export function goalDetail(g: Goal, { money, month }: Say): string {
  if (g.done) return 'Reached';
  if (g.kind === 'loan') {
    if (g.onTrack) return g.planned > 0 ? `${money(g.planned)} a month on top of the EMI gets it there.` : 'The EMI alone gets it there.';
    return `${money(g.monthly)} a month on top of the EMI would end it by ${month(g.deadline!)}.`;
  }
  if (!g.accounts.length && !g.funds.length) return 'Edit it and choose where the money is, so it can count.';
  const parts = [];
  if (g.kind === 'emergency' && g.baseline) {
    parts.push(g.amount ? `Covers ${g.covered ?? 0} months at ${money(g.baseline)} a month.` : `${money(g.saved)} of ${money(g.target)}, at ${money(g.baseline)} a month.`);
  }
  if (g.planned > 0 && g.projected) {
    const late = g.deadline && g.projected > g.deadline ? `, after your date of ${month(g.deadline)}` : '';
    parts.push(`At ${money(g.planned)} a month it gets there in ${month(g.projected)}${late}.`);
  } else if (!g.suggested && !g.changes.length) parts.push(g.deadline ? `Nothing goes in regularly yet, and your date is ${month(g.deadline)}.` : 'Nothing goes in regularly yet. Add a date to see what each month would need.');
  return parts.join(' ');
}
export const goalStatus = (g: Goal) => (g.done ? 'Reached' : g.onTrack ? 'On track' : g.deadline ? 'Behind' : `${Math.floor(((g.saved + g.spent) / Math.max(g.target, 1)) * 100)}% there`);
export function targetText(t: Target | undefined, { money, month }: Say): string {
  if (!t) return 'no target';
  if (t.type === 'DEBT' || t.type === 'MF') return `${money(t.target)} a month`;
  return t.targetMonth ? `${money(t.target)} by ${month(t.targetMonth)}` : `${money(t.target)}`;
}
/** The target a goal suggests, and when it starts if that isn't now. */
export const suggestionText = (t: Target, thisMonth: string, say: Say) =>
  `${targetText(t, say)}${t.creationMonth && t.creationMonth > thisMonth ? `, from ${say.month(t.creationMonth)}` : ''}`;
/** Says so when the goals ask for more than the income expected next month leaves. */
export function goalsShort(g: Goals, money: (v: number) => string): string {
  if (g.asks <= 0) return '';
  const left = Math.max(g.leaves, 0);
  if (g.asks <= left) return `Goals need ${money(g.asks)} next month. Expected income leaves ${money(left)} for them.`;
  return `Goals need ${money(g.asks)} next month and expected income leaves ${money(left)}. Give one a later date or a smaller amount, or free up ${money(g.asks - left)} elsewhere.`;
}

export type Draft = {
  kind: GoalKind;
  name: string;
  description: string;
  /** Whether an emergency fund is an amount or months of expenses. */
  measure: 'amount' | 'months';
  amount: string;
  accounts: string[];
  months: string;
  scope: 'usual' | 'essentials';
  expenses: string[];
  deadline: string;
  loanId: string;
  /** Category id to its part of the amount, for goals that were divided up. */
  funds: Record<string, string>;
};
export const newDraft = (kind: GoalKind): Draft => ({
  kind,
  name: '',
  description: '',
  measure: 'amount',
  amount: '',
  accounts: [],
  months: '6',
  scope: 'usual',
  expenses: [],
  deadline: '',
  loanId: '',
  funds: {},
});
export const draftOf = (g: Goal): Draft => ({
  kind: g.kind,
  name: g.name,
  description: g.description ?? '',
  measure: g.kind === 'emergency' && !g.amount ? 'months' : 'amount',
  amount: g.amount ? String(g.amount) : '',
  accounts: g.accounts.map((a) => a.accountId),
  months: String(g.months ?? 6),
  scope: g.scope ?? 'usual',
  expenses: g.expenses,
  deadline: g.deadline ?? '',
  loanId: g.loanId ?? '',
  funds: Object.fromEntries(g.funds.map((f) => [f.categoryId, f.target ? String(f.target) : ''])),
});
/** A month of the expenses an emergency fund would cover. Setting money aside for it isn't one. */
export function draftBaseline(d: Draft, o: GoalOptions): number {
  const chosen = o.categories.filter((c) => (d.scope === 'usual' ? !(c.id in d.funds) : d.expenses.includes(c.id)));
  return chosen.reduce((sum, c) => sum + c.usual, 0) + (chosen.length ? o.loanPayments : 0);
}
const amount = /^\d+(\.\d{1,2})?$/;
/** What to save, or undefined while something is missing. */
export function draftInput(d: Draft, startMonth?: string): GoalInput | undefined {
  const base = {
    name: d.name.trim(),
    description: d.description.trim(),
    kind: d.kind,
    deadline: d.deadline,
    startMonth,
    accounts: d.kind === 'loan' ? [] : d.accounts.map((accountId) => ({ accountId })),
    expenses: [] as string[],
    funds: Object.keys(d.funds).map((categoryId) => ({ categoryId })),
  };
  if (!base.name) return undefined;
  if (d.kind === 'loan') {
    if (!d.loanId || !d.deadline) return undefined;
    return { ...base, loanId: d.loanId, funds: base.funds.slice(0, 1) };
  }
  if (d.kind === 'emergency' && d.measure === 'months') {
    const months = Number(d.months);
    if (!Number.isInteger(months) || months < 1 || months > 60 || (d.scope === 'essentials' && !d.expenses.length)) return undefined;
    return { ...base, months, scope: d.scope, expenses: d.scope === 'essentials' ? d.expenses : [] };
  }
  const total = Number(d.amount);
  if (!amount.test(d.amount) || total <= 0) return undefined;
  // Parts that no longer add up to the amount are dropped.
  const parts = Object.values(d.funds).map(Number);
  if (d.kind === 'spend' && parts.length && parts.every((v) => v > 0) && Math.abs(parts.reduce((a, b) => a + b, 0) - total) < 0.005)
    return { ...base, amount: total, funds: Object.entries(d.funds).map(([categoryId, v]) => ({ categoryId, target: Number(v) })) };
  return { ...base, amount: total };
}
