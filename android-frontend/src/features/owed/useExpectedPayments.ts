import { useCallback } from 'react';
import { apiClient } from '../../utils/api';
import { useLoaded } from '../../utils/useLoaded';
import { refundInto, type CategoryPart } from '../transactions/split';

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

const path = 'expected-payments';
export const KINDS: { value: ExpectedKind; label: string }[] = [
  { value: 'refund', label: 'Refund' },
  { value: 'reimbursement', label: 'Reimbursement' },
  { value: 'lent', label: 'Money lent' }
];
export const isOpen = (e: ExpectedPayment) => e.status === 'waiting' || e.status === 'overdue';
export const remaining = (e: ExpectedPayment) => Math.max(0, Math.round((e.amount - e.received) * 100) / 100);
export const totalOwed = (list: ExpectedPayment[]) =>
  Math.round(list.filter(isOpen).reduce((sum, e) => sum + remaining(e), 0) * 100) / 100;
/** What a purchase cost after the money that came back for it. */
export const netCost = (cost: number, list: ExpectedPayment[]) =>
  Math.round((cost - list.reduce((sum, e) => sum + e.received, 0)) * 100) / 100;
export const overdueBy = (due: string, today: string) => Math.round((Date.parse(today) - Date.parse(due)) / 86400000);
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
  const { data: list, busy, error, reload, run } = useLoaded(load, () => 'Could not load the money you expect.');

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
  const match = async (e: ExpectedPayment, credit: string, useCategory: boolean, part = '') => {
    const query = `useCategory=${useCategory}${part && `&category=${part}`}`;
    const done = await run(() => apiClient.put(`${path}/${e.id}/matches/${credit}?${query}`, {}));
    if (done && useCategory) onCategory?.();
    return done;
  };
  return {
    list,
    busy,
    error,
    retry: reload,
    create: (input: ExpectedInput) => run(() => apiClient.post(path, input)),
    update,
    remove: (e: ExpectedPayment) => run(() => apiClient.delete(`${path}/${e.id}`)),
    match,
    /** Never suggest this credit for it again. */
    refuse: (e: ExpectedPayment, credit: string) => run(() => apiClient.put(`${path}/${e.id}/refused/${credit}`, {})),
    unmatch: (e: ExpectedPayment, credit: string) => run(() => apiClient.delete(`${path}/${e.id}/matches/${credit}`)),
    candidates: useCallback((id: string) => apiClient.get<ExpectedTransaction[]>(`${path}/${id}/candidates`), [])
  };
}
export type ExpectedPayments = ReturnType<typeof useExpectedPayments>;
