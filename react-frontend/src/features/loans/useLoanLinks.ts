import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { apiClient } from '../../utils/api';

type Part = { accountId: string; amount: number; rate?: number };
export type LoanTerm = { accountId: string; effectiveOn: string; amount: number; rate: number; base: boolean };
type Plan = { sourceId: string; effectiveOn: string; endedOn?: string | null; parts: Part[] };
type Payment = {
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
type Links = {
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
type Details = { interestRate: number; monthlyPayment: number; loanStartDate: string; interestByMonth?: boolean };
const path = 'loan-metadata/links';

export const today = () => {
  const d = new Date();
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
};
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
    '': "This doesn't match your EMIs. Check the split",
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

/**
 * A loan's dated terms, the loans that share its payment, and the lender's
 * balances to compare with. Every loan has its own terms; a link only says
 * which loans one payment covers.
 */
export function useLoanLinks(
  id: string,
  accounts: { id?: string; name: string; budgetId: string; balance?: number }[],
  metadata: Record<string, Details>,
) {
  // A return to the same loan is a new selection. All three responses must
  // belong to this visit before the history or its write actions are available.
  const selection = useMemo(() => ({ id }), [id]);
  const active = useRef<typeof selection | null>(null);
  const [loaded, setLoaded] = useState<{
    selection: typeof selection;
    links: Links;
    checks: LoanCheck[];
    postings: LoanPosting[];
  }>();
  const history = loaded?.selection === selection ? loaded : undefined;
  const links = history?.links;
  const checks = history?.checks ?? [];
  const postings = history?.postings ?? [];
  const [prepaying, setPrepaying] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);
  useLayoutEffect(() => {
    active.current = selection;
    setPrepaying('');
    setBusy(false);
    setError('');
    return () => {
      active.current = null;
    };
  }, [selection]);

  // Editing a loan's details moves its calculated balance and first terms.
  const key = JSON.stringify([accounts.map((a) => [a.budgetId, a.id, a.balance]), metadata]);
  useEffect(() => {
    if (!id) return;
    let live = true;
    Promise.all([
      apiClient.get<Links>(path),
      apiClient.get<LoanCheck[]>(`loan-metadata/${id}/balance-checks`),
      apiClient.get<LoanPosting[]>(`loan-metadata/${id}/prepayments`),
    ])
      .then(([value, balances, paid]) => {
        if (!live || active.current !== selection) return;
        setLoaded({ selection, links: value, checks: balances, postings: paid });
        setError('');
      })
      .catch(() => {
        if (live && active.current === selection) {
          setLoaded(undefined);
          setError('Could not load the loan history.');
        }
      });
    return () => {
      live = false;
    };
  }, [key, id, reload, selection]);

  const termsOf = (accountId: string) => (links?.terms ?? []).filter((t) => t.accountId === accountId);
  const termOn = (accountId: string, day: string) => termsOf(accountId).find((t) => t.effectiveOn <= day);
  const terms = termsOf(id);
  const covers = (p: { parts: Part[] }, k: string) => p.parts.some((x) => x.accountId === k);
  const open = (links?.plans ?? []).filter((p) => !p.endedOn);
  const plan = open.find((p) => covers(p, id));
  /** The earliest day a new link can start: after any earlier link of these loans. */
  const linkableFrom = (ids: string[]) =>
    [
      ...ids.map(startOf),
      ...(links?.plans ?? []).filter((p) => p.endedOn && ids.some((k) => covers(p, k))).map((p) => p.endedOn ?? ''),
    ]
      .sort()
      .pop() ?? '';
  const source = plan?.sourceId ?? id;
  // Includes payments from links that have ended.
  const payments = (links?.payments ?? []).filter((p) => covers(p, id));
  // An extra payment to linked loans waits for review, so offer those here too.
  const prepayable: LoanPosting[] = [
    ...payments
      .filter((p) => p.review)
      .map((p) => {
        const due = p.parts.reduce((sum, x) => sum + (termOn(x.accountId, p.date)?.amount ?? 0), 0);
        const { id: key, version, date, total: amount, parts } = p;
        return { id: key, version, date, amount, prepaid: 0, suggested: amount > due * 1.05 ? amount : 0, review: true, parts };
      }),
    ...postings,
  ];
  const choices = accounts.flatMap((a) =>
    a.id && metadata[a.id] && a.id !== id && !open.some((p) => covers(p, a.id as string))
      ? [a.id]
      : [],
  );
  const name = (accountId: string) => accounts.find((a) => a.id === accountId)?.name ?? 'Loan';
  const startOf = (accountId: string) => metadata[accountId]?.loanStartDate ?? '';

  async function run(work: () => Promise<unknown>) {
    if (!links || busy || active.current !== selection) return false;
    setBusy(true);
    setError('');
    try {
      await work();
      if (active.current !== selection) return false;
      setReload((v) => v + 1);
      return true;
    } catch (e) {
      if (active.current !== selection) return false;
      const message = e instanceof Error ? e.message : '';
      setError(message || 'Could not save. Refresh and try again.');
      return false;
    } finally {
      if (active.current === selection) setBusy(false);
    }
  }
  const post = (body: object) => run(() => apiClient.post(path, { revision: links?.revision, ...body }));

  return {
    id,
    ready: !!links,
    revision: links?.revision,
    terms,
    current: termOn(id, today()) ?? terms[terms.length - 1],
    termOn,
    start: startOf(id),
    startOf,
    interestByMonth: !!metadata[id]?.interestByMonth,
    linkableFrom,
    settlement: links?.settlements.find((x) => x.accountId === id),
    settlements: links?.settlements ?? [],
    plan,
    source,
    payments,
    choices,
    reviews: (links?.reviews ?? []).filter((r) => covers(r, id)),
    /** Saves every confirmed split together. */
    confirmReviews: (decisions: LoanDecision[]) =>
      run(() => apiClient.post(`${path}/review`, { revision: links?.revision, decisions })),
    name,
    checks,
    prepayable,
    /** Changes with prepayments and settlements; history depends on it. */
    prepaidKey: JSON.stringify([postings, links?.settlements]),
    prepaying,
    setPrepaying,
    quote: (accountId: string, on: string) =>
      apiClient.get<LoanQuote>(`loan-metadata/${accountId}/prepayments/quote?on=${on}`),
    /**
     * Marks `prepaid` of a payment. A combined payment under review is split first:
     * all of it to this loan, or this loan's EMI plus the extra and the others' EMIs.
     */
    savePrepayment: (accountId: string, p: LoanPosting, prepaid: number, lowered?: { emi: number; from: string }) => {
      const share = (k: string) => termOn(k, p.date)?.amount ?? 0;
      const all = Math.round((p.amount - prepaid) * 100) === 0;
      const parts = p.review
        ? p.parts?.map((x) => ({
            accountId: x.accountId,
            amount: all
              ? x.accountId === accountId
                ? p.amount
                : 0
              : Math.round((share(x.accountId) + (x.accountId === accountId ? prepaid : 0)) * 100) / 100,
            rate: 0,
          }))
        : undefined;
      return run(() =>
        apiClient.put(`loan-metadata/${accountId}/prepayments/${p.id}`, {
          version: p.version,
          revision: links?.revision,
          amount: all ? null : prepaid,
          effect: lowered ? 'emi' : 'term',
          emi: lowered?.emi ?? 0,
          emiFrom: lowered?.from ?? '',
          parts,
        }),
      );
    },
    removePrepayment: (p: LoanPosting) =>
      run(() => apiClient.delete(`loan-metadata/${id}/prepayments/${p.id}`)),
    busy,
    error,
    saveTerm: (effectiveOn: string, amount: number, rate: number) =>
      post({ kind: 'terms', sourceId: id, effectiveOn, parts: [{ accountId: id, amount, rate }] }),
    removeTerm: (effectiveOn: string) =>
      post({ kind: 'removed', sourceId: id, effectiveOn, parts: [{ accountId: id, amount: 0, rate: 0 }] }),
    link: (accountIds: string[], effectiveOn: string) =>
      post({
        kind: 'link',
        sourceId: source,
        effectiveOn,
        parts: accountIds.map((accountId) => ({ accountId, amount: 0, rate: 0 })),
      }),
    /** `from` is the first day each loan is paid on its own. */
    unlink: (from: string) =>
      post({
        kind: 'unlink',
        sourceId: source,
        effectiveOn: from,
        parts: plan?.parts.map((x) => ({ accountId: x.accountId, amount: 0, rate: 0 })),
      }),
    settle: (s: Omit<LoanSettlement, 'accountId' | 'calculated'>) =>
      run(() => apiClient.put(`loan-metadata/${id}/settlement`, s)),
    reopen: () => run(() => apiClient.delete(`loan-metadata/${id}/settlement`)),
    allocate: (p: Payment, parts: Part[]) =>
      post({
        sourceId: p.sourceId,
        effectiveOn: p.date,
        paymentId: p.id,
        paymentVersion: p.version,
        parts: parts.map((x) => ({ ...x, rate: 0 })),
      }),
    saveCheck: (asOf: string, outstanding: number | null) =>
      run(() => apiClient.put(`loan-metadata/${id}/balance-checks`, { asOf, outstanding })),
    refresh: () => setReload((v) => v + 1),
  };
}
export type LoanLinks = ReturnType<typeof useLoanLinks>;
export type LoanPaymentEntry = Payment;
