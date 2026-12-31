import { useCallback, useState } from 'react';
import { apiClient } from '../../utils/api';
import { useLoaded } from '../../utils/useLoaded';
import { refundInto, type CategoryPart } from '../transactions/split';
import { isOpen, remaining, type ExpectedAnswer } from './owedText';

export type ExpectedKind = 'refund' | 'reimbursement' | 'lent';
export type ExpectedTransaction = {
  id: string;
  date: string;
  payee: string;
  account: string;
  amount: number;
  categoryId?: string | null;
  categoryName?: string;
  /** Set when it's split; categoryId is then the largest part. */
  categoryParts?: CategoryPart[];
};
export type ExpectedPayment = {
  id: string;
  kind: ExpectedKind;
  party: string;
  amount: number;
  received: number;
  /** The most an open refund can be, given the purchase's other refunds. */
  refundLimit?: number;
  dueDate?: string | null;
  note?: string;
  status: 'waiting' | 'overdue' | 'received' | 'closed';
  /** The purchase or payment it's about. */
  transaction?: ExpectedTransaction | null;
  matches: ExpectedTransaction[];
  /** A credit that could be it; nothing is matched until someone confirms. */
  suggestion?: ExpectedTransaction | null;
  /** Where it stands while it's open, in words. */
  follow?: { state: 'watching' | 'found' | 'check'; text: string } | null;
};
export type ExpectedInput = {
  kind: ExpectedKind;
  party: string;
  amount: number;
  dueDate: string | null;
  note: string;
  transactionId?: string | null;
  closed?: boolean;
};

/** A refund a shop says is coming. Nothing is expected until someone agrees. */
export type RefundNotice = {
  id: string;
  party: string;
  amount: number;
  dueDate?: string | null;
  /** The order or booking number. */
  reference?: string;
  receivedOn: string;
  /** Payments it could be for, likeliest first. */
  purchases: ExpectedTransaction[];
  /** The one it is about, when there is little doubt. */
  likely?: string;
};

const path = 'expected-payments';
export const KINDS: { value: ExpectedKind; label: string }[] = [
  { value: 'refund', label: 'Refund' },
  { value: 'reimbursement', label: 'Reimbursement' },
  { value: 'lent', label: 'Money lent' }
];
export const totalOwed = (list: ExpectedPayment[]) =>
  Math.round(list.filter(isOpen).reduce((sum, e) => sum + remaining(e), 0) * 100) / 100;
/** What a purchase cost after the money that came back for it. */
export const netCost = (cost: number, list: ExpectedPayment[]) =>
  Math.round((cost - list.reduce((sum, e) => sum + e.received, 0)) * 100) / 100;
/** What is left of a purchase to expect back, after its open refunds. */
export const refundRoom = (cost: number, purchase: string, list: ExpectedPayment[]) =>
  Math.max(
    0,
    list.reduce(
      (left, e) => (e.kind === 'refund' && e.status !== 'closed' && e.transaction?.id === purchase ? left - Math.round(e.amount * 100) : left),
      Math.round(cost * 100)
    )
  ) / 100;
/** A week from today, for giving it more time. */
export const nextWeek = (today: string) => new Date(Date.parse(today) + 7 * 86400000).toISOString().slice(0, 10);
/** Where the credit could go, given what it's for. */
export const offersCategory = (e: ExpectedPayment, credit: ExpectedTransaction) =>
  e.transaction ? refundInto(e.transaction, credit) : null;

/** Money expected back, for the whole budget or one transaction. */
export function useExpectedPayments(transactionId?: string, onCategory?: () => void) {
  const load = useCallback(
    () => apiClient.get<ExpectedPayment[]>(transactionId ? `${path}?transactionId=${transactionId}` : path),
    [transactionId]
  );
  const { data: list, busy, error, reload, run: save } = useLoaded(load, () => 'Could not load the money you expect.');

  const loadNotices = useCallback(() => apiClient.get<RefundNotice[]>(`${path}/notices`), []);
  const notices = useLoaded(transactionId ? null : loadNotices, () => 'Could not load refund notices.');
  const [answers, setAnswers] = useState<Record<string, ExpectedAnswer | undefined>>({});
  const run = async (call: () => Promise<unknown>) => {
    const done = await save(call);
    if (done && !transactionId) notices.reload();
    return done;
  };
  const update = (e: ExpectedPayment, change: Partial<ExpectedInput>) =>
    run(() =>
      apiClient.put(`${path}/${e.id}`, {
        kind: e.kind,
        party: e.party,
        amount: e.amount,
        dueDate: e.dueDate ?? null,
        note: e.note ?? '',
        closed: e.status === 'closed',
        ...change
      })
    );
  /** part names one of a split purchase's categories, when the amount doesn't say which. */
  const match = async (
    e: ExpectedPayment,
    credit: ExpectedTransaction,
    { useCategory, part = '', into }: { useCategory: boolean; part?: string; into?: string }
  ) => {
    const done = await run(() => apiClient.put(`${path}/${e.id}/matches/${credit.id}?useCategory=${useCategory}${part && `&category=${part}`}`, {}));
    if (done) setAnswers((all) => ({ ...all, [e.id]: { credit, matched: true, into: useCategory ? into : undefined } }));
    if (done && useCategory) onCategory?.();
    return done;
  };
  /** Never suggest this credit for it again. */
  const refuse = async (e: ExpectedPayment, credit: ExpectedTransaction) => {
    const done = await run(() => apiClient.put(`${path}/${e.id}/refused/${credit.id}`, {}));
    if (done) setAnswers((all) => ({ ...all, [e.id]: { credit, matched: false } }));
    return done;
  };
  /** Takes back the last answer, with the category it moved. */
  const undo = async (e: ExpectedPayment) => {
    const answer = answers[e.id];
    if (!answer) return false;
    const done = await run(() => apiClient.delete(`${path}/${e.id}/answers/${answer.credit.id}`));
    if (done) setAnswers((all) => ({ ...all, [e.id]: undefined }));
    if (done && answer.into) onCategory?.();
    return done;
  };
  const unmatch = async (e: ExpectedPayment, credit: string) => {
    const done = await run(() => apiClient.delete(`${path}/${e.id}/matches/${credit}`));
    if (done) setAnswers((all) => (all[e.id]?.credit.id === credit ? { ...all, [e.id]: undefined } : all));
    return done;
  };
  return {
    list,
    notices: transactionId ? [] : notices.data ?? [],
    busy,
    error: error || notices.error,
    retry: () => {
      reload();
      if (!transactionId) notices.reload();
    },
    create: (input: ExpectedInput) => run(() => apiClient.post(path, input)),
    update,
    acceptNotice: (n: RefundNotice, purchase: string) =>
      run(() => apiClient.post(`${path}/notices/${n.id}`, { transactionId: purchase || null })),
    dismissNotice: (n: RefundNotice) => run(() => apiClient.delete(`${path}/notices/${n.id}`)),
    remove: (e: ExpectedPayment) => run(() => apiClient.delete(`${path}/${e.id}`)),
    answers,
    match,
    refuse,
    undo,
    unmatch,
    candidates: useCallback((id: string) => apiClient.get<ExpectedTransaction[]>(`${path}/${id}/candidates`), [])
  };
}
export type ExpectedPayments = ReturnType<typeof useExpectedPayments>;
