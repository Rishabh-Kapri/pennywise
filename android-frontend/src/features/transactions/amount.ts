import { shareIn } from './split';
import type { Transaction } from './types';

/** The part of a transaction in these categories, signed; `whole` is the full payment when only some of it is. */
export function amountIn(txn: Transaction, categoryIds: readonly string[] = []): { net: number; whole?: number } {
  const whole = (txn.inflow ?? 0) - (txn.outflow ?? 0);
  const share = shareIn(txn.categoryParts, categoryIds);
  return share === null ? { net: whole } : { net: whole < 0 ? -share : share, whole };
}
