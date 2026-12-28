import type { TransactionColumns } from '@/features/transactions/types/transaction.types';
import styles from './TransactionColumns.module.css';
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
    <span className={`${styles.amountCell} ${net > 0 ? styles.amountInflow : ''} ${whole === undefined ? '' : styles.shareCell}`}>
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

/** A column that takes `flex` of the row and cuts long text off. */
const stretch = (flex: string): TransactionColumns['layout'] => ({
  flex,
  textAlign: 'left',
  minWidth: 0,
  overflow: 'hidden',
});

const dateCol: TransactionColumns = {
  key: 'date',
  label: 'Date',
  layout: { flex: '0 0 12rem', textAlign: 'left' },
  className: styles.dateCell,
  render: renderDate,
};

const payeeCol = (flex: string): TransactionColumns => ({
  key: 'payeeName',
  label: 'Payee',
  layout: stretch(flex),
  render: renderPayee,
});

const categoryCol = (flex: string): TransactionColumns => ({
  key: 'categoryName',
  label: 'Category',
  layout: stretch(flex),
  render: (txn) => <CategoryName txn={txn} />,
});

const noteCol = (flex: string): TransactionColumns => ({
  key: 'note',
  label: 'Note',
  layout: stretch(flex),
  className: styles.note,
});

/** With a category filter on, a split payment shows its share: "₹4,200 of ₹6,000". */
const amountCol = (categoryIds: string[]): TransactionColumns => ({
  key: 'outflow',
  label: 'Amount',
  layout: { flex: '0 0 8rem', textAlign: 'right' },
  render: (txn) => renderAmount(txn, categoryIds),
});

export const allAccountColumns = (categoryIds: string[]): TransactionColumns[] => [
  {
    key: 'accountName',
    label: 'Account',
    layout: stretch('0 0 4.5rem'),
    render: (txn) => <AccountLabel txn={txn} />,
  },
  dateCol,
  payeeCol('1 1 24%'),
  categoryCol('1 1 18%'),
  noteCol('1 1 11%'),
  amountCol(categoryIds),
];

export const oneAccountColumns = (categoryIds: string[]): TransactionColumns[] => [
  dateCol,
  payeeCol('1 1 28%'),
  categoryCol('1 1 22%'),
  noteCol('1 1 13%'),
  amountCol(categoryIds),
  {
    key: 'balance',
    label: 'Balance',
    layout: { flex: '0 0 8rem', textAlign: 'right' },
    className: styles.balanceCell,
    render: (txn) => formatBudgetAmount(txn.balance ?? 0),
  },
];
