import { useCallback } from 'react';
import { useAppSelector } from '@/app/hooks';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import type { Payee } from '../types/payee.types';

/**
 * Whether a payee can be merged, deleted or given rules. The API refuses an account's transfer
 * payee and the starting balance payee, which reports use to tell opening balances from income.
 */
export function useIsOrdinaryPayee() {
  const startingId = useAppSelector(selectSelectedBudget)?.metadata?.startingBalPayeeId;
  return useCallback((payee: Payee) => !payee.transferAccountId && payee.id !== startingId, [startingId]);
}
