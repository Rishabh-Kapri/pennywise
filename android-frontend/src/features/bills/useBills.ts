import { useCallback, useEffect, useState } from 'react';
import { apiClient } from '../../utils/api';
import type { ExpectedTransaction } from '../owed/useExpectedPayments';
import { refreshWidgets } from '../widgets/refresh';
import type { Bill, BillInput, CardDue, Repeating } from './bills';

/** Upcoming bills and payments that look like they repeat. */
export function useBills() {
  const [bills, setBills] = useState<Bill[]>();
  const [cards, setCards] = useState<CardDue[]>([]);
  const [repeating, setRepeating] = useState<Repeating[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);
  useEffect(() => {
    let live = true;
    Promise.all([
      apiClient.get<Bill[]>('bills'),
      apiClient.get<Repeating[]>('bills/suggestions'),
      apiClient.get<CardDue[]>('bills/cards')
    ])
      .then(([list, found, dues]) => {
        if (!live) return;
        setBills(list);
        setRepeating(found);
        setCards(dues);
        setError('');
      })
      .catch(() => {
        if (live) setError('Could not load your bills.');
      });
    return () => {
      live = false;
    };
  }, [reload]);
  const run = async (call: () => Promise<unknown>) => {
    if (busy) return false;
    setBusy(true);
    setError('');
    try {
      await call();
      setReload((v) => v + 1);
      void refreshWidgets(['Bills']);
      return true;
    } catch (e) {
      setError(e instanceof Error && e.message ? e.message : 'Could not save this.');
      return false;
    } finally {
      setBusy(false);
    }
  };
  return {
    bills,
    cards,
    repeating,
    busy,
    error,
    retry: () => setReload((v) => v + 1),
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
