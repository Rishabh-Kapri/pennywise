import { formatDate } from '@/utils/date.utils';
import type { MobileFilter } from '@/features/transactions/components/TransactionHeader/TransactionHeader';
import { isSplit } from '../split';
import type { Category } from '@/features/category/types/category.types';
import { TransactionStatus, type ListItem, type MonthGroupStats, type Transaction } from '../types/transaction.types';
import { amountIn } from './amount';

const HEADER_ROW_HEIGHT = 64;
const TXN_ROW_HEIGHT = 60;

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

export function getTransactionRowHeight(item?: ListItem) {
  return item?.type === 'header' ? HEADER_ROW_HEIGHT : TXN_ROW_HEIGHT;
}

/** Rows under their month. With a category filter on, a split payment counts for its share. */
export function groupTransactions(txns: Transaction[], categoryIds: string[]): ListItem[] {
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
      items.push({ type: 'row', txn });
    }
  }

  return items;
}

interface RowFilter {
  accountId: string;
  pendingOnly: boolean;
  search: string;
  mobileFilter: MobileFilter;
  /** Named so a search finds every category of a split payment. */
  categories: Category[];
}

/** The loaded transactions the toolbar leaves on screen. */
export function filterTransactions(
  transactions: Transaction[],
  { accountId, pendingOnly, search, mobileFilter, categories }: RowFilter,
) {
  const needle = search.trim().toLowerCase();
  const found = new Set(
    needle ? categories.filter(({ name }) => name.toLowerCase().includes(needle)).map(({ id }) => id) : [],
  );
  const matches = (txn: Transaction) =>
    [txn.payeeName, txn.categoryName, txn.note, txn.accountName].some((value) =>
      value?.toLowerCase().includes(needle),
    ) ||
    (isSplit(txn.categoryParts) && txn.categoryParts.some((part) => found.has(part.categoryId)));

  return transactions.filter((txn) => {
    if (accountId && txn.accountId !== accountId) return false;
    // Drops a row as soon as it's approved, without reloading the list.
    if (pendingOnly && txn.status !== TransactionStatus.UNAPPROVED) return false;
    if (needle && !matches(txn)) return false;
    if (mobileFilter === 'incoming') return (txn.inflow ?? 0) > 0;
    if (mobileFilter === 'outgoing') return (txn.outflow ?? 0) > 0;
    if (mobileFilter === 'week') return isThisWeek(txn);
    return true;
  });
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
