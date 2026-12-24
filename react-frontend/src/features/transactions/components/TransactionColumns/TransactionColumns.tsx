import type { TransactionColumns } from '@/features/transactions/types/transaction.types';
import styles from '../Transaction/Transaction.module.css';
import { getLocaleDate } from '@/utils/date.utils';
import { formatBudgetAmount } from '@/utils/format';
import type { Transaction } from '../../types/transaction.types';
import { formatSourceTime } from '../../utils/sourceTime';
import { AccountLabel } from './AccountLabel';
import { amountIn } from '../../utils/amount';
import { CategoryName } from './CategoryName';

function renderAmount(txn: Transaction, categoryIds?: string[]) {
  const { net, whole } = amountIn(txn, categoryIds);
  if (net === 0) return '–';
  return (
    <span className={`${styles.amountCell} ${net > 0 ? styles.amountInflow : styles.amountOutflow} ${whole === undefined ? '' : styles.shareCell}`}>
      {net > 0 ? '+' : '-'}
      {formatBudgetAmount(Math.abs(net))}
      {whole !== undefined && <span className={styles.wholeAmount}>of {formatBudgetAmount(Math.abs(whole))}</span>}
    </span>
  );
}

function renderDate(txn: Transaction) {
  const time = formatSourceTime(txn.occurredAt);
  const date = getLocaleDate(txn.date, { month: 'short', day: 'numeric', year: 'numeric' }, ['en-GB']);
  if (!time) return date;
  return (
    <>
      {date}
      <span className={styles.dateTime}>{time}</span>
    </>
  );
}

function renderPayee(txn: Transaction) {
  return txn.payeeName ? <span className={styles.payeeName}>{txn.payeeName}</span> : <span className={styles.note}>–</span>;
}

const allAccountTxnCols: TransactionColumns[] = [
  {
    key: 'accountName',
    label: 'Account',
    layout: { flex: '0 0 4.5rem', textAlign: 'left', minWidth: 0, overflow: 'hidden' },
    render: (txn) => <AccountLabel txn={txn} />,
  },
  {
    key: 'date',
    label: 'Date',
    layout: { flex: '0 0 12rem', textAlign: 'left' },
    className: ['dateCell'],
    render: renderDate,
  },
  {
    key: 'payeeName',
    label: 'Payee',
    layout: { flex: '1 1 24%', textAlign: 'left', minWidth: 0, overflow: 'hidden' },
    render: renderPayee,
  },
  {
    key: 'categoryName',
    label: 'Category',
    layout: { flex: '1 1 18%', textAlign: 'left', minWidth: 0, overflow: 'hidden' },
    render: (txn) => <CategoryName txn={txn} />,
  },
  {
    key: 'note',
    label: 'Note',
    layout: { flex: '1 1 11%', textAlign: 'left', minWidth: 0, overflow: 'hidden' },
    className: ['note'],
  },
  {
    key: 'outflow',
    label: 'Amount',
    layout: { flex: '0 0 8rem', textAlign: 'right' },
    render: renderAmount,
  },
];

const specificAccountTxnCols: TransactionColumns[] = [
  {
    key: 'date',
    label: 'Date',
    layout: { flex: '0 0 12rem', textAlign: 'left' },
    className: ['dateCell'],
    render: renderDate,
  },
  {
    key: 'payeeName',
    label: 'Payee',
    layout: { flex: '1 1 28%', textAlign: 'left', minWidth: 0, overflow: 'hidden' },
    render: renderPayee,
  },
  {
    key: 'categoryName',
    label: 'Category',
    layout: { flex: '1 1 22%', textAlign: 'left', minWidth: 0, overflow: 'hidden' },
    render: (txn) => <CategoryName txn={txn} />,
  },
  {
    key: 'note',
    label: 'Note',
    layout: { flex: '1 1 13%', textAlign: 'left', minWidth: 0, overflow: 'hidden' },
    className: ['note'],
  },
  {
    key: 'outflow',
    label: 'Amount',
    layout: { flex: '0 0 8rem', textAlign: 'right' },
    render: renderAmount,
  },
  {
    key: 'balance',
    label: 'Balance',
    layout: { flex: '0 0 8rem', textAlign: 'right' },
    className: ['balanceCell'],
    render: (txn) => formatBudgetAmount(txn.balance ?? 0),
  },
];

/** The list's columns. With a category filter on, a split payment shows its share: "₹4,200 of ₹6,000". */
export function transactionColumns(oneAccount: boolean, categoryIds: string[]): TransactionColumns[] {
  const cols = oneAccount ? specificAccountTxnCols : allAccountTxnCols;
  if (!categoryIds.length) return cols;
  return cols.map((col) => (col.key === 'outflow' ? { ...col, render: (txn) => renderAmount(txn, categoryIds) } : col));
}
