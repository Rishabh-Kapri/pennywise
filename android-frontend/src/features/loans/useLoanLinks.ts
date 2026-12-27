import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { apiClient } from '../../utils/api';
import {
  type Links,
  type LoanCheck,
  type LoanDecision,
  type LoanPosting,
  type LoanQuote,
  type LoanSettlement,
  type Part,
  type Payment
} from './loanRules';
import { todayKey } from '../../utils/date';

type Details = { interestRate: number; monthlyPayment: number; loanStartDate: string; interestByMonth?: boolean };
const path = 'loan-metadata/links';

async function loadLoan(id: string) {
  const [links, checks, postings] = await Promise.all([
    apiClient.get<Links>(path),
    apiClient.get<LoanCheck[]>(`loan-metadata/${id}/balance-checks`),
    apiClient.get<LoanPosting[]>(`loan-metadata/${id}/prepayments`)
  ]);
  return { links, checks, postings };
}

/**
 * A loan's dated terms, the loans that share its payment, and the lender's
 * balances to compare with. Every loan has its own terms; a link only says
 * which loans one payment covers.
 */
export function useLoanLinks(
  id: string,
  accounts: { id?: string; name: string; budgetId: string; balance?: number }[],
  metadata: Record<string, Details>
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
    loadLoan(id)
      .then((result) => {
        if (!live || active.current !== selection) return;
        setLoaded({ selection, ...result });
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
      ...(links?.plans ?? []).filter((p) => p.endedOn && ids.some((k) => covers(p, k))).map((p) => p.endedOn ?? '')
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
    ...postings
  ];
  const choices = accounts.flatMap((a) =>
    a.id && metadata[a.id] && a.id !== id && !open.some((p) => covers(p, a.id as string))
      ? [a.id]
      : []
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
    current: termOn(id, todayKey()) ?? terms[terms.length - 1],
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
            rate: 0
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
          parts
        })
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
        parts: accountIds.map((accountId) => ({ accountId, amount: 0, rate: 0 }))
      }),
    /** `from` is the first day each loan is paid on its own. */
    unlink: (from: string) =>
      post({
        kind: 'unlink',
        sourceId: source,
        effectiveOn: from,
        parts: plan?.parts.map((x) => ({ accountId: x.accountId, amount: 0, rate: 0 }))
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
        parts: parts.map((x) => ({ ...x, rate: 0 }))
      }),
    saveCheck: (asOf: string, outstanding: number | null) =>
      run(() => apiClient.put(`loan-metadata/${id}/balance-checks`, { asOf, outstanding })),
    refresh: () => setReload((v) => v + 1)
  };
}
export type LoanLinks = ReturnType<typeof useLoanLinks>;
export type LoanPaymentEntry = Payment;
