import { useCallback } from 'react';
import { useAppDispatch } from '../../../app/hooks';
import { updateTransactionStatus } from '../store/transactionSlice';
import type { Transaction } from '../types';

/** Approves a transaction from its row. `onApproved` must be stable: the rows are memoized. */
export function useApproveTransaction(onApproved: () => void) {
  const dispatch = useAppDispatch();

  return useCallback(
    (txn: Transaction) => {
      if (!txn.id) return;
      void dispatch(updateTransactionStatus({ id: txn.id, status: 'APPROVED', version: txn.version }))
        .unwrap()
        .then(onApproved)
        .catch(() => undefined);
    },
    [dispatch, onApproved]
  );
}
