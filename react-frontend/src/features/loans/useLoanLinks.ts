import { useEffect, useState } from 'react';
import { apiClient } from '../../utils/api';

type Part = { accountId: string; amount: number; rate?: number };
export type LoanTerm = { accountId: string; effectiveOn: string; amount: number; rate: number; base: boolean };
type Plan = { sourceId: string; effectiveOn: string; parts: Part[] };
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
type Links = { revision: number; terms: LoanTerm[]; plans: Plan[]; payments: Payment[] };
export type LoanCheck = { asOf: string; outstanding: number; calculated: number };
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
};
export type LoanQuote = { balance: number; emi: number; rate: number; nextDue: string };
type Details = { interestRate: number; monthlyPayment: number; loanStartDate: string };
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
  const [links, setLinks] = useState<Links>();
  const [checks, setChecks] = useState<LoanCheck[]>([]);
  const [postings, setPostings] = useState<LoanPosting[]>([]);
  const [prepaying, setPrepaying] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);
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
        if (!live) return;
        setLinks(value);
        setChecks(balances);
        setPostings(paid);
        setError('');
      })
      .catch(() => {
        if (live) setError('Could not load the loan history.');
      });
    return () => {
      live = false;
    };
  }, [key, id, reload]);

  const termsOf = (accountId: string) => (links?.terms ?? []).filter((t) => t.accountId === accountId);
  const termOn = (accountId: string, day: string) => termsOf(accountId).find((t) => t.effectiveOn <= day);
  const terms = termsOf(id);
  const plan = links?.plans.find((p) => p.parts.some((x) => x.accountId === id));
  const source = plan?.sourceId ?? id;
  const payments = plan ? (links?.payments ?? []).filter((p) => p.sourceId === source) : [];
  // An extra payment to linked loans waits for review, so offer those here too.
  const prepayable: LoanPosting[] = [
    ...payments
      .filter((p) => p.review)
      .map((p) => {
        const due = plan?.parts.reduce((sum, x) => sum + (termOn(x.accountId, p.date)?.amount ?? 0), 0) ?? 0;
        const { id: key, version, date, total: amount } = p;
        return { id: key, version, date, amount, prepaid: 0, suggested: amount > due ? amount : 0, review: true };
      }),
    ...postings,
  ];
  const choices = accounts.flatMap((a) =>
    a.id && metadata[a.id] && a.id !== id && !links?.plans.some((p) => p.parts.some((x) => x.accountId === a.id))
      ? [a.id]
      : [],
  );
  const name = (accountId: string) => accounts.find((a) => a.id === accountId)?.name ?? 'Loan';
  const startOf = (accountId: string) => metadata[accountId]?.loanStartDate ?? '';

  async function run(work: () => Promise<unknown>) {
    if (busy) return false;
    setBusy(true);
    setError('');
    try {
      await work();
      setReload((v) => v + 1);
      return true;
    } catch (e) {
      const message = e instanceof Error ? e.message : '';
      setError(message || 'Could not save. Refresh and try again.');
      return false;
    } finally {
      setBusy(false);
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
    plan,
    source,
    payments,
    choices,
    name,
    checks,
    prepayable,
    /** Changes whenever a prepayment does; history depends on it. */
    prepaidKey: JSON.stringify(postings),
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
        ? plan?.parts.map((x) => ({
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
