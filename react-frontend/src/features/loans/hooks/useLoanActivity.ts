import { useEffect, useMemo, useState } from 'react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { fetchAllTransaction } from '@/features/transactions/store/transactionSlice';
import type { Transaction } from '@/features/transactions/types/transaction.types';
import { apiClient } from '@/utils';

/** A loan's transactions, loaded while `active`, and their categories by the paired transaction. */
export function useLoanActivity(accountId: string | undefined, active: boolean) {
  const dispatch = useAppDispatch();
  const rows = useAppSelector((state) => state.transactions.transactions);
  const transactions = useMemo(() => rows.filter((row) => row.accountId === accountId), [rows, accountId]);

  useEffect(() => {
    if (active && accountId) {
      dispatch(fetchAllTransaction({ accountIds: [accountId] }));
    }
  }, [active, accountId, dispatch]);

  // Build category lookup from paired transfer transactions
  const [categoryMap, setCategoryMap] = useState<Record<string, string>>({});
  useEffect(() => {
    if (!active || transactions.length === 0) return;

    const idsNeedingCategory = transactions
      .filter((t) => !t.categoryName && t.transferTransactionId)
      .map((t) => t.transferTransactionId!);

    if (idsNeedingCategory.length === 0) return;

    // Fetch all transactions to find the paired ones with categories
    apiClient
      .get<Transaction[]>('transactions/normalized')
      .then((allTxns) => {
        const map: Record<string, string> = {};
        for (const txn of allTxns) {
          if (txn.id && idsNeedingCategory.includes(txn.id) && txn.categoryName) {
            map[txn.id] = txn.categoryName;
          }
        }
        setCategoryMap(map);
      })
      .catch(() => {
        /* silent */
      });
  }, [active, transactions]);

  return { transactions, categoryMap };
}
