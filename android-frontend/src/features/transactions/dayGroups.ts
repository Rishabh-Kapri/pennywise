import { amountIn } from './amount';
import type { Transaction } from './types';

export interface DayGroup {
  title: string;
  /** what came in less what went out; transfers don't count */
  total: number;
  data: Transaction[];
}

/** Splits a list already in date order into its days. A split payment counts only its share of `categoryIds`. */
export function groupByDay(transactions: Transaction[], categoryIds?: string[]): DayGroup[] {
  const grouped: DayGroup[] = [];
  for (const txn of transactions) {
    const last = grouped[grouped.length - 1];
    const net = txn.transferAccountId ? 0 : amountIn(txn, categoryIds).net;
    if (last && last.title === txn.date) {
      last.data.push(txn);
      last.total += net;
    } else {
      grouped.push({ title: txn.date, total: net, data: [txn] });
    }
  }
  return grouped;
}
