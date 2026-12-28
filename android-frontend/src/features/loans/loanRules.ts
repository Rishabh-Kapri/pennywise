export type Part = { accountId: string; amount: number; rate?: number };
export type LoanTerm = { accountId: string; effectiveOn: string; amount: number; rate: number; base: boolean };
type Plan = { sourceId: string; effectiveOn: string; endedOn?: string | null; parts: Part[] };
export type Payment = {
  sourceId: string;
  id: string;
  version: number;
  date: string;
  total: number;
  review: boolean;
  manual: boolean;
  parts: Part[];
};
/** Payments of one amount that match no EMI total, with a suggested split. */
export type LoanReview = {
  sourceId: string;
  total: number;
  /** Why the split is suggested; empty for a guess. */
  reason: 'interest' | 'rounding' | 'single' | 'earlier' | '';
  parts: Part[];
  /** Oldest first. */
  payments: { id: string; version: number; date: string }[];
  /** The split can become each loan's EMI from the first payment on. */
  canContinue: boolean;
};
export type LoanDecision = Pick<LoanReview, 'sourceId' | 'parts' | 'payments'> & { continue: boolean };
export type LoanSettlement = {
  accountId: string;
  settledOn: string;
  principal: number;
  interest: number;
  charges: number;
  reference: string;
  paymentId?: string;
  /** Pennywise's balance just before that day. */
  calculated: number;
};
export type Links = {
  revision: number;
  terms: LoanTerm[];
  plans: Plan[];
  payments: Payment[];
  reviews?: LoanReview[];
  settlements: LoanSettlement[];
};
export type LoanCheck = {
  asOf: string;
  outstanding: number;
  calculated: number;
  /** Calculated with interest counted the other way: by calendar month, or between EMI dates. */
  otherCycle?: number;
};
export type LoanPosting = {
  id: string;
  version: number;
  date: string;
  amount: number;
  prepaid: number;
  effect?: 'term' | 'emi';
  emi?: number;
  emiFrom?: string;
  /** How much of an unmarked payment looks extra. */
  suggested: number;
  /** A combined payment nobody has split yet; amount is the whole debit. */
  review?: boolean;
  parts?: Part[];
};
export type LoanQuote = { balance: number; emi: number; rate: number; nextDue: string };

export const isDay = (value: string) =>
  /^\d{4}-\d{2}-\d{2}$/.test(value) &&
  !Number.isNaN(Date.parse(value)) &&
  new Date(value).toISOString().slice(0, 10) === value;
export const isMoney = (value: string) => /^\d+(\.\d{1,2})?$/.test(value);
export const isRate = (value: string) => /^\d{1,3}(\.\d{1,3})?$/.test(value);

export const isLoanNumber = (value: string) => /^[A-Za-z0-9 /-]{0,40}$/.test(value);

/** Lenders round interest each month, so a few rupees apart is a match. */
export const checkMatches = (gap: number) => Math.abs(gap) < 10;

/** The gap disappears when interest is counted the other way. */
export const otherCycleFits = (c: LoanCheck) =>
  !checkMatches(c.calculated - c.outstanding) &&
  c.otherCycle !== undefined &&
  checkMatches(c.otherCycle - c.outstanding);

/** What a suggested split is based on. */
export const reviewReason = (r: LoanReview) =>
  ({
    interest: 'Interest from the disbursal to the first EMI',
    rounding: 'Your EMIs, rounded by the bank',
    single: "Matches one loan's EMI",
    earlier: 'Split the way you did before',
    '': "This doesn't match your EMIs. Check the split"
  })[r.reason];

/**
 * Changes one loan's share. With two loans the other one takes the rest, so
 * the split always adds up.
 */
export const changeShare = (r: Pick<LoanReview, 'total' | 'parts'>, shares: Record<string, string>, id: string, value: string) => {
  const next = { ...shares, [id]: value };
  const rest = Math.round((r.total - Number(value)) * 100) / 100;
  if (r.parts.length === 2 && isMoney(value) && rest >= 0)
    next[r.parts.find((x) => x.accountId !== id)?.accountId ?? id] = String(rest);
  return next;
};

/** The split as numbers, or undefined while it doesn't add up to the payment. */
export const splitOf = (r: LoanReview, shares: Record<string, string>) => {
  if (!r.parts.every((x) => isMoney(shares[x.accountId] ?? ''))) return undefined;
  const parts = r.parts.map((x) => ({ accountId: x.accountId, amount: Number(shares[x.accountId]), rate: 0 }));
  const sum = parts.reduce((cents, x) => cents + Math.round(x.amount * 100), 0);
  return sum === Math.round(r.total * 100) ? parts : undefined;
};

/** Same rate and end date: the EMI falls in proportion to the principal. */
export const lowerEmi = (q: LoanQuote, prepaid: number) => Math.ceil(q.emi * (1 - prepaid / q.balance));

/** Months of EMIs a prepayment removes at today's EMI, or 0 when it can't be worked out. */
export const monthsSaved = (q: LoanQuote, prepaid: number) => {
  const r = q.rate / 1200;
  const months = (balance: number) =>
    r ? -Math.log(1 - (balance * r) / q.emi) / Math.log(1 + r) : balance / q.emi;
  const saved = Math.round(months(q.balance) - months(Math.max(q.balance - prepaid, 0)));
  return Number.isFinite(saved) ? saved : 0;
};
