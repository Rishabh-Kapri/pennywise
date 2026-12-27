import { useCallback } from 'react';
import { apiClient } from '../../utils/api';
import { useLoaded } from '../../utils/useLoaded';
import type { ExpectedTransaction } from '../owed/useExpectedPayments';
import { refreshWidgets } from '../widgets/refresh';
import type { Bill, BillInput, CardDue, Repeating } from './bills';

async function loadBills() {
  const [bills, repeating, cards] = await Promise.all([
    apiClient.get<Bill[]>('bills'),
    apiClient.get<Repeating[]>('bills/suggestions'),
    apiClient.get<CardDue[]>('bills/cards')
  ]);
  return { bills, repeating, cards };
}

/** Upcoming bills and payments that look like they repeat. */
export function useBills() {
  const { data, busy, error, reload, run: save } = useLoaded(loadBills, () => 'Could not load your bills.');


  const run = async (call: () => Promise<unknown>) => {
    const saved = await save(call);
    if (saved) void refreshWidgets(['Bills']);
    return saved;
  };
  return {
    bills: data?.bills,
    cards: data?.cards ?? [],
    repeating: data?.repeating ?? [],
    busy,
    error,
    retry: reload,
    add: (input: BillInput) => run(() => apiClient.post('bills', input)),
    update: (b: Bill, change: Partial<BillInput>) =>
      run(() => apiClient.put(`bills/${b.id}`, { party: b.party, amount: b.amount, dueDate: b.dueDate, ...change })),
    pay: (b: Bill, transactionId: string) => run(() => apiClient.put(`bills/${b.id}/payment/${transactionId}`, {})),
    unpay: (b: Bill) => run(() => apiClient.delete(`bills/${b.id}/payment`)),
    candidates: useCallback((id: string) => apiClient.get<ExpectedTransaction[]>(`bills/${id}/candidates`), []),
    /** The user's word that a card statement is settled, or taking it back. */
    settleCard: (d: CardDue, paid: boolean) => {
      const url = `bills/${d.statementId}/cards/${d.accountId}`;
      return run(() => (paid ? apiClient.put(url, {}) : apiClient.delete(url)));
    },
    /** Watches for the payment from now on. */
    track: (r: Repeating, autopay: boolean, subscription: boolean) =>
      run(() =>
        apiClient.post('recurring-transactions', {
          name: r.payee,
          accountId: r.accountId,
          payeeId: r.payeeId,
          categoryId: r.categoryId ?? null,
          amount: r.amount,
          note: '',
          frequency: 'MONTHLY',
          intervalCount: 1,
          nextDate: r.nextDate,
          mode: 'track',
          autopay,
          subscription
        })
      ),
    dismiss: (r: Repeating) => run(() => apiClient.delete(`bills/suggestions/${r.payeeId}`))
  };
}
export type Bills = ReturnType<typeof useBills>;
