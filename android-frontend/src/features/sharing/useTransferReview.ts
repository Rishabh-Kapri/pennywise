import { useAppDispatch, useAppSelector } from '../../app/hooks';
import { fetchAllCategoryGroups, fetchInflowAmount } from '../category/store/categorySlice';
import { useState } from 'react';
import { apiClient } from '../../utils/api';

type Entry = { id: string; version: number; account: string; date: string; payee: string; category: string };
type Pair = { debit: Entry; credit: Entry; amount: string; referenceMatch: boolean; timeMatch: boolean; accountMatch: boolean; ambiguous: boolean };
const path = 'audit/transfer-candidates';

export function useTransferReview() {
  const dispatch = useAppDispatch();
  const month = useAppSelector((state) => state.budgets.selectedMonth);
  const [pairs, setPairs] = useState<Pair[]>();
  const [index, setIndex] = useState(0);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const pair = pairs?.[index];

  async function review(action?: 'link' | 'separate') {
    if (busy || (action && !pair)) return;
    setBusy(true);
    setMessage('');
    try {
      if (action) {
        await apiClient.post(path, { pair, action });
        if (action === 'link') {
          dispatch(fetchInflowAmount());
          if (month) dispatch(fetchAllCategoryGroups(month));
        }
        setMessage(action === 'link' ? 'Linked. Undo is available in Budget history.' : 'Kept separate.');
      }
      setPairs(undefined);
      setIndex(0);
      const results = await apiClient.get<Pair[]>(path);
      setPairs(results);
    } catch {
      setPairs(undefined);
      setMessage(previous => previous ? previous + ' Refresh to continue.' : 'Could not verify the matches. Refresh before trying again.');
    } finally {
      setBusy(false);
    }
  }

  const describe = (entry: Entry) => [entry.date, entry.payee, entry.category || 'Uncategorized'].filter(Boolean).join(' · ');
  return {
    evidence: pair && [
      pair.referenceMatch && 'Matching bank reference',
      pair.accountMatch && 'Payee matches account name',
      pair.timeMatch && 'Times within 5 minutes',
    ].filter(Boolean).join(' · ') || 'Amount and dates only',
    pair, busy, message, review, describe, empty: pairs?.length === 0,
    position: pairs?.length ? (index + 1) + ' of ' + pairs.length + (pairs.length === 50 ? '+' : '') : '',
    next: pairs && pairs.length > 1 ? () => setIndex((index + 1) % pairs.length) : undefined
  };
}
