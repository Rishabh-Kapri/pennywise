import { parseAmount } from '@/utils/expression';
import { formatDate, getTodaysDate } from '@/utils/date.utils';
import type { TransactionColumns } from '@/features/transactions/types/transaction.types';
import { transactionColumns } from '@/features/transactions/components/TransactionColumns/TransactionColumns';
import type { MobileFilter } from '@/features/transactions/components/TransactionHeader/TransactionHeader';
import { amountIn } from '../../utils/amount';
import { signedParts } from '../../split';
import {
  TransactionStatus,
  type ListItem,
  type MonthGroupStats,
  type Transaction,
  type TransactionDTO,
} from '../../types/transaction.types';

export const HEADER_ROW_HEIGHT = 64;
export const TXN_ROW_HEIGHT = 60;
export const MOBILE_ROW_HEIGHT = 188;

function getTransactionDate(txn: Transaction) {
  return new Date(`${txn.date}T00:00:00`);
}

function isThisWeek(txn: Transaction) {
  const today = new Date();
  const startOfWeek = new Date(today);
  startOfWeek.setHours(0, 0, 0, 0);
  startOfWeek.setDate(today.getDate() - today.getDay());

  const endOfWeek = new Date(startOfWeek);
  endOfWeek.setDate(startOfWeek.getDate() + 7);

  const txnDate = getTransactionDate(txn);
  return txnDate >= startOfWeek && txnDate < endOfWeek;
}

export function getTransactionColumns(accountId: string, categoryIds: string[]): TransactionColumns[] {
  return transactionColumns(Boolean(accountId), categoryIds);
}

export function getTransactionRowHeight(isMobile: boolean, item?: ListItem) {
  if (isMobile) return MOBILE_ROW_HEIGHT;
  return item?.type === 'header' ? HEADER_ROW_HEIGHT : TXN_ROW_HEIGHT;
}

/** Rows under their month. With a category filter on, a split payment counts for its share. */
export function groupTransactions(txns: Transaction[], categoryIds: string[] = []): ListItem[] {
  const groups = new Map<string, { label: string; txns: Transaction[] }>();

  for (const txn of txns) {
    const [year, month] = txn.date.split('-');
    const key = `${year}-${month}`;
    if (!groups.has(key)) {
      const date = new Date(Number(year), Number(month) - 1, 1);
      const label = formatDate(date, { month: 'long', year: 'numeric' }, 'en-US');
      groups.set(key, { label, txns: [] });
    }
    groups.get(key)!.txns.push(txn);
  }

  const items: ListItem[] = [];
  let runningIndex = 0;

  for (const [key, group] of groups) {
    const stats = group.txns.reduce<MonthGroupStats>(
      (acc, transaction) => {
        const { net } = amountIn(transaction, categoryIds);
        return {
          count: acc.count + 1,
          totalInflow: acc.totalInflow + Math.max(net, 0),
          totalOutflow: acc.totalOutflow + Math.max(-net, 0),
        };
      },
      { count: 0, totalInflow: 0, totalOutflow: 0 },
    );

    items.push({ type: 'header', key, label: group.label, stats });
    for (const txn of group.txns) {
      items.push({ type: 'row', txn, originalIndex: runningIndex++ });
    }
  }

  return items;
}

export function filterTransactions(
  transactions: Transaction[],
  mobileFilter: MobileFilter,
) {
  return transactions.filter((txn) => {
    if (mobileFilter === 'incoming') return (txn.inflow ?? 0) > 0;
    if (mobileFilter === 'outgoing') return (txn.outflow ?? 0) > 0;
    if (mobileFilter === 'week') return isThisWeek(txn);
    return true;
  });
}

export function buildTransactionPayload(txn: Transaction): TransactionDTO {
  // form inputs can leave strings behind; the API wants a number
  const outflow = Number(txn.outflow) || 0;
  const inflow = Number(txn.inflow) || 0;
  const amount = outflow ? -Math.abs(outflow) : Math.abs(inflow);
  return {
    id: txn.id || undefined,
    budgetId: txn.budgetId,
    accountId: txn.accountId,
    payeeId: txn.payeeId,
    categoryId: txn.categoryId === '' ? null : txn.categoryId,
    date: txn.date,
    amount,
    categoryParts: txn.categoryParts ? signedParts(amount, txn.categoryParts) : undefined,
    note: txn.note ?? '',
    status: txn.status ?? TransactionStatus.MANUAL,
    tagIds: txn.tagIds ?? [],
    // pass location through so a plain edit doesn't wipe an existing pin
    locationLat: txn.locationLat ?? null,
    locationLng: txn.locationLng ?? null,
    locationName: txn.locationName ?? null,
    locationSource: txn.locationSource ?? null,
  };
}

export function createEmptyTransaction({
  budgetId,
  accountId,
  balance,
}: {
  budgetId: string;
  accountId: string;
  balance: number;
}): Transaction {
  return {
    id: '',
    budgetId,
    date: getTodaysDate(),
    outflow: null,
    inflow: null,
    balance,
    note: '',
    accountName: '',
    accountId,
    payeeName: '',
    payeeId: '',
    categoryName: '',
    categoryId: '',
    transferAccountId: null,
    transferTransactionId: null,
    tagIds: [],
  };
}

/**
 * The change an inline text field makes. The amount fields take arithmetic
 * ("1200+300") and throw when it doesn't parse; an outflow below zero turns
 * into an inflow.
 */
export function parseInputValue(key: keyof Transaction, value: string | number): Partial<Transaction> {
  if (key !== 'outflow' && key !== 'inflow') {
    return { [key]: value };
  }
  const result = parseAmount(value);
  if (key === 'inflow') {
    return { inflow: result };
  }
  if (result >= 0) {
    return { inflow: result || null, outflow: null };
  }
  return { outflow: Math.abs(result), inflow: null };
}

/** Editing a transaction the pipeline left unapproved approves it. */
export function approvedByEdit(txn: Transaction): Transaction {
  return txn.status === TransactionStatus.UNAPPROVED ? { ...txn, status: TransactionStatus.APPROVED } : txn;
}

export function getStickyHeaderForStartIndex(listItems: ListItem[], startIndex: number) {
  if (listItems[startIndex]?.type === 'header') {
    return null;
  }

  for (let i = startIndex - 1; i >= 0; i--) {
    const item = listItems[i];
    if (item?.type === 'header') {
      return { label: item.label, stats: item.stats };
    }
  }

  return null;
}
