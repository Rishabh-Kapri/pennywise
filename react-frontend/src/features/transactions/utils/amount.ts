import { shareIn } from '../split';
import type { Transaction } from '../types/transaction.types';

/** A transaction's effect on its account: inflow positive, outflow negative. */
export const transactionNet = (txn: Pick<Transaction, 'inflow' | 'outflow'>) => (txn.inflow ?? 0) - (txn.outflow ?? 0);

/** The part of it in these categories, signed; `whole` is the full payment when only some of it is. */
export function amountIn(txn: Transaction, categoryIds: readonly string[] = []): { net: number; whole?: number } {
  const whole = transactionNet(txn);
  const share = shareIn(txn.categoryParts, categoryIds);
  return share === null ? { net: whole } : { net: whole < 0 ? -share : share, whole };
}
