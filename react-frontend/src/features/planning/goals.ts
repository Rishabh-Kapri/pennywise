export type GoalKind = 'emergency' | 'loan' | 'spend';
export type Target = { type: string; target: number; targetMonth?: string };
export type GoalInput = {
  name: string;
  kind: GoalKind;
  /** YYYY-MM, or empty when there's none. */
  deadline?: string;
  months?: number;
  scope?: 'usual' | 'essentials';
  expenses: string[];
  loanId?: string | null;
  startMonth?: string;
  funds: { categoryId: string; target?: number }[];
};
export type Goal = GoalInput & {
  id: string;
  funds: { categoryId: string; target?: number; spent: number }[];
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
  changes: { categoryId: string; name: string; from?: Target; to: Target }[];
};
export type Goals = { goals: Goal[]; asks: number; leaves: number };
export type GoalOptions = {
  categories: { id: string; name: string; group: string; available: number; usual: number }[];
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
  if (g.kind === 'emergency') return `${g.covered ?? 0} of ${g.months} months covered`;
  return `${money(g.saved + g.spent)} of ${money(g.target)}`;
}
export function goalDetail(g: Goal, { money, month }: Say): string {
  if (g.done) return g.kind === 'spend' ? `${money(g.spent)} spent, ${money(g.saved)} still available` : 'Reached';
  if (g.kind === 'loan') {
    if (g.onTrack) return g.planned > 0 ? `${money(g.planned)} a month on top of the EMI gets it there.` : 'The EMI alone gets it there.';
    return `${money(g.monthly)} a month on top of the EMI would end it by ${month(g.deadline!)}.`;
  }
  const parts = [];
  if (g.kind === 'emergency') parts.push(`${money(g.saved)} of ${money(g.target)}, at ${money(g.baseline ?? 0)} a month.`);
  else parts.push(`${money(g.spent)} spent, ${money(g.saved)} still available.`);
  if (g.deadline) parts.push(`Needs ${money(g.monthly)} a month until ${month(g.deadline)}.`);
  if (g.planned > 0 && g.projected) parts.push(`At ${money(g.planned)} a month it’s there by ${month(g.projected)}.`);
  else parts.push('Nothing is planned for it yet.');
  return parts.join(' ');
}
export const goalStatus = (g: Goal) => (g.done ? 'Reached' : g.onTrack ? 'On track' : 'Behind');
export function targetText(t: Target | undefined, { money, month }: Say): string {
  if (!t) return 'no target';
  if (t.type === 'DEBT' || t.type === 'MF') return `${money(t.target)} a month`;
  return t.targetMonth ? `${money(t.target)} by ${month(t.targetMonth)}` : `${money(t.target)}`;
}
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
  months: string;
  scope: 'usual' | 'essentials';
  expenses: string[];
  deadline: string;
  loanId: string;
  /** Category id to amount; the amount only matters when saving for something. */
  funds: Record<string, string>;
};
export const newDraft = (kind: GoalKind): Draft => ({
  kind,
  name: '',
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
  months: String(g.months ?? 6),
  scope: g.scope ?? 'usual',
  expenses: g.expenses,
  deadline: g.deadline ?? '',
  loanId: g.loanId ?? '',
  funds: Object.fromEntries(g.funds.map((f) => [f.categoryId, f.target ? String(f.target) : ''])),
});
/** A month of the expenses an emergency fund would cover. */
export function draftBaseline(d: Draft, o: GoalOptions): number {
  const chosen = o.categories.filter((c) => d.scope === 'usual' || d.expenses.includes(c.id));
  return chosen.reduce((sum, c) => sum + c.usual, 0) + (chosen.length ? o.loanPayments : 0);
}
const amount = /^\d+(\.\d{1,2})?$/;
/** What to save, or undefined while something is missing. */
export function draftInput(d: Draft, startMonth?: string): GoalInput | undefined {
  const funds = Object.entries(d.funds);
  const base = { name: d.name.trim(), kind: d.kind, deadline: d.deadline, startMonth, expenses: [] as string[] };
  if (!base.name) return undefined;
  if (d.kind === 'loan') {
    if (!d.loanId || !d.deadline) return undefined;
    return { ...base, loanId: d.loanId, funds: funds.slice(0, 1).map(([categoryId]) => ({ categoryId })) };
  }
  if (!funds.length) return undefined;
  if (d.kind === 'emergency') {
    const months = Number(d.months);
    if (!Number.isInteger(months) || months < 1 || months > 60 || (d.scope === 'essentials' && !d.expenses.length)) return undefined;
    return { ...base, months, scope: d.scope, expenses: d.scope === 'essentials' ? d.expenses : [], funds: funds.map(([categoryId]) => ({ categoryId })) };
  }
  if (funds.some(([, v]) => !amount.test(v) || Number(v) <= 0)) return undefined;
  return { ...base, funds: funds.map(([categoryId, v]) => ({ categoryId, target: Number(v) })) };
}
