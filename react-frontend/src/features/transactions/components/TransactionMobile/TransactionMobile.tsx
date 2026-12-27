import { useEffect, useMemo, useState } from 'react';
import type { Transaction } from '../../types/transaction.types';
import { categoryLabel } from '../../split';
import { amountIn } from '../../utils/amount';
import { getLocaleDate } from '@/utils/date.utils';
import { formatAmount } from '@/utils/format';
import { dateLabel } from './dateLabel';
import { MobileAccount } from './MobileAccount';
import { MobileTransactionDetail } from './MobileTransactionDetail';
import styles from './TransactionMobile.module.css';

interface DateGroup {
  date: string;
  rows: { txn: Transaction; index: number }[];
}

function groupByDate(transactions: Transaction[]) {
  const groups = new Map<string, DateGroup>();
  transactions.forEach((txn, index) => {
    const group = groups.get(txn.date) ?? { date: txn.date, rows: [] };
    group.rows.push({ txn, index });
    groups.set(txn.date, group);
  });
  return Array.from(groups.values());
}

function TransactionCard({
  txn,
  isSelected,
  showAccountName,
  categoryIds,
  onClick,
}: {
  txn: Transaction;
  isSelected: boolean;
  showAccountName: boolean;
  categoryIds: string[];
  onClick: () => void;
}) {
  const { net: amount, whole } = amountIn(txn, categoryIds);
  const isInflow = amount > 0;

  return (
    <button type="button" className={`${styles.card} ${isSelected ? styles.selected : ''}`} onClick={onClick}>
      <div className={styles.topRow}>
        <span className={styles.payee}>{txn.payeeName || txn.accountName || 'Transaction'}</span>
        <span className={styles.date}>{dateLabel(txn)}</span>
      </div>
      <div className={styles.bottomRow}>
        <span className={`${styles.amount} ${isInflow ? styles.inflow : ''}`}>
          {isInflow ? '+' : '-'} {formatAmount(Math.abs(amount))}
          {whole !== undefined && <span className={styles.whole}> of {formatAmount(Math.abs(whole))}</span>}
        </span>
        <span className={styles.category}>{categoryLabel(txn.categoryName, txn.categoryParts) || 'Uncategorized'}</span>
      </div>
      {showAccountName && txn.accountName && (
        <div className={styles.account}>
          <MobileAccount txn={txn} />
        </div>
      )}
    </button>
  );
}

interface Props {
  transactions: Transaction[];
  selectedTransactionId?: string;
  showAccountName: boolean;
  /** The category filter: a split payment shows its share of these. */
  categoryIds: string[];
  onSelectTransaction: (transaction: Transaction) => void;
}

export function TransactionMobile({
  transactions,
  selectedTransactionId,
  showAccountName,
  categoryIds,
  onSelectTransaction,
}: Props) {
  const [activeIndex, setActiveIndex] = useState<number | null>(null);
  const groups = useMemo(() => groupByDate(transactions), [transactions]);

  useEffect(() => {
    if (activeIndex !== null && activeIndex >= transactions.length) {
      setActiveIndex(null);
    }
  }, [activeIndex, transactions.length]);

  const show = (index: number) => {
    setActiveIndex(index);
    onSelectTransaction(transactions[index]);
  };

  if (transactions.length === 0) {
    return (
      <div className={styles.empty}>
        <span>No transactions found</span>
      </div>
    );
  }

  if (activeIndex !== null && transactions[activeIndex]) {
    return (
      <MobileTransactionDetail
        txn={transactions[activeIndex]}
        onBack={() => setActiveIndex(null)}
        onPrevious={activeIndex > 0 ? () => show(activeIndex - 1) : undefined}
        onNext={activeIndex < transactions.length - 1 ? () => show(activeIndex + 1) : undefined}
      />
    );
  }

  return (
    <div className={styles.list}>
      {groups.map(({ date, rows }) => (
        <section key={date} className={styles.group}>
          <div className={styles.dateHeader}>
            <span>{getLocaleDate(date, { day: '2-digit', month: 'long' }, ['en-GB'])}</span>
          </div>
          <div className={styles.cards}>
            {rows.map(({ txn, index }) => (
              <TransactionCard
                key={txn.id ?? `${txn.date}-${index}`}
                txn={txn}
                isSelected={selectedTransactionId === txn.id}
                showAccountName={showAccountName}
                categoryIds={categoryIds}
                onClick={() => show(index)}
              />
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}
