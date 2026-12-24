
import { ArrowLeft, CalendarDots as CalendarDays, CaretLeft as ChevronLeft, CaretRight as ChevronRight, FileText, Info, PencilLine, Receipt as ReceiptText } from '@phosphor-icons/react';
import type { Transaction } from '../../types/transaction.types';
import { formatSourceTime } from '../../utils/sourceTime';
import styles from '../Transaction/Transaction.module.css';
import { useEffect, useMemo, useState } from 'react';
import { AccountLogo } from '@/features/accounts/components/BankLogo/AccountLogo';
import { formatAmount } from '@/utils/format';
import { amountIn, transactionNet } from '../../utils/amount';
import { categoryLabel, describeParts, isSplit } from '../../split';
import { useAppSelector } from '@/app/hooks';

function MobileAccount({ txn }: { txn: Transaction }) {
  return (
    <span className={styles.mobileAccountLabel}>
      <AccountLogo accountId={txn.accountId} name={txn.accountName} size="xs" />
      <span>{txn.accountName || 'Account'}</span>
    </span>
  );
}

interface TransactionMobileProps {
  transactions: Transaction[];
  selectedTransactionId?: string;
  showAccountName: boolean;
  /** The category filter: a split payment shows its share of these. */
  categoryIds: string[];
  onSelectTransaction: (index: number, transaction: Transaction) => void;
}

function getTransactionDate(txn: Transaction) {
  return new Date(`${txn.date}T00:00:00`);
}

function getDateGroupLabel(txn: Transaction) {
  return getTransactionDate(txn).toLocaleDateString('en-GB', {
    day: '2-digit',
    month: 'long',
  });
}

function getCardDateLabel(txn: Transaction) {
  const date = getTransactionDate(txn).toLocaleDateString('en-US', {
    month: 'short',
    day: 'numeric',
  });
  const time = formatSourceTime(txn.occurredAt);
  return time ? `${date} · ${time}` : date;
}

function getDetailDateLabel(txn: Transaction) {
  const date = getTransactionDate(txn).toLocaleDateString('en-US', {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    year: '2-digit',
  });
  const time = formatSourceTime(txn.occurredAt);
  return time ? `${date} · ${time}` : date;
}

interface TransactionCardView {
  amount: number;
  whole?: number;
  cardDateLabel: string;
  index: number;
  isInflow: boolean;
  txn: Transaction;
}

interface TransactionDateGroup {
  key: string;
  label: string;
  transactions: TransactionCardView[];
}

function groupTransactionsByDate(transactions: Transaction[], categoryIds: string[]) {
  const groups = new Map<string, TransactionDateGroup>();

  transactions.forEach((txn, index) => {
    const key = txn.date;
    const { net: amount, whole } = amountIn(txn, categoryIds);
    const cardView: TransactionCardView = {
      amount,
      whole,
      cardDateLabel: getCardDateLabel(txn),
      index,
      isInflow: amount > 0,
      txn,
    };

    const existingGroup = groups.get(key);

    if (existingGroup) {
      existingGroup.transactions.push(cardView);
      return;
    }

    groups.set(key, {
      key,
      label: getDateGroupLabel(txn),
      transactions: [cardView],
    });
  });

  return Array.from(groups.values());
}

export function TransactionMobile({
  transactions,
  selectedTransactionId,
  showAccountName,
  categoryIds,
  onSelectTransaction,
}: TransactionMobileProps) {
  const [activeIndex, setActiveIndex] = useState<number | null>(null);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const groupedTransactions = useMemo(
    () => groupTransactionsByDate(transactions, categoryIds),
    [transactions, categoryIds],
  );
  const hasTransactions = useMemo(
    () => groupedTransactions.length > 0,
    [groupedTransactions],
  );
  const activeTransaction = useMemo(
    () => (activeIndex === null ? null : transactions[activeIndex]),
    [activeIndex, transactions],
  );
  const activeAmount = useMemo(
    () => (activeTransaction ? transactionNet(activeTransaction) : 0),
    [activeTransaction],
  );
  const canGoPrevious = useMemo(
    () => activeIndex !== null && activeIndex > 0,
    [activeIndex],
  );
  const canGoNext = useMemo(
    () => activeIndex !== null && activeIndex < transactions.length - 1,
    [activeIndex, transactions.length],
  );

  useEffect(() => {
    if (activeIndex !== null && activeIndex >= transactions.length) {
      setActiveIndex(null);
    }
  }, [activeIndex, transactions.length]);

  if (!hasTransactions) {
    return (
      <div className={styles.mobileEmptyState}>
        <span>No transactions found</span>
      </div>
    );
  }

  if (activeTransaction && activeIndex !== null) {
    const isInflow = activeAmount > 0;

    return (
      <div className={styles.mobileDetail}>
        <div className={styles.mobileDetailNav}>
          <button
            type="button"
            className={styles.mobileIconButton}
            aria-label="Back to transactions"
            onClick={() => setActiveIndex(null)}>
            <ArrowLeft size={24} />
          </button>
          <div className={styles.mobileDetailStepper}>
            <button
              type="button"
              className={styles.mobileIconButton}
              aria-label="Previous transaction"
              disabled={!canGoPrevious}
              onClick={() => {
                const nextIndex = activeIndex - 1;
                setActiveIndex(nextIndex);
                onSelectTransaction(nextIndex, transactions[nextIndex]);
              }}>
              <ChevronLeft size={24} />
            </button>
            <button
              type="button"
              className={styles.mobileIconButton}
              aria-label="Next transaction"
              disabled={!canGoNext}
              onClick={() => {
                const nextIndex = activeIndex + 1;
                setActiveIndex(nextIndex);
                onSelectTransaction(nextIndex, transactions[nextIndex]);
              }}>
              <ChevronRight size={24} />
            </button>
          </div>
        </div>

        <section className={styles.mobileDetailHero}>
          <div
            className={`${styles.mobileDetailAmount} ${
              isInflow ? styles.mobileTxnInflow : ''
            }`}>
            {isInflow ? '+' : '-'}{' '}
            {formatAmount(Math.abs(activeAmount))}
          </div>
          <div className={styles.mobileDetailCategory}>
            {isSplit(activeTransaction.categoryParts)
              ? describeParts(activeTransaction.categoryParts, (id) => categories.find((c) => c.id === id)?.name)
              : activeTransaction.categoryName || 'Uncategorized'}
          </div>
        </section>

        <section className={styles.mobileDetailMetaGrid}>
          <div>
            <span>From</span>
            <strong>
              <MobileAccount txn={activeTransaction} />
            </strong>
          </div>
          <div>
            <span>On</span>
            <strong>{getDetailDateLabel(activeTransaction)}</strong>
          </div>
        </section>

        <section className={styles.mobileDetailPanel}>
          <div className={styles.mobileDetailRow}>
            <PencilLine size={22} />
            <div>
              <span>Paid to</span>
              <strong>{activeTransaction.payeeName || 'Transaction'}</strong>
            </div>
            <ChevronRight size={22} />
          </div>
        </section>

        <section className={styles.mobileDetailPanel}>
          <div className={styles.mobileDetailRow}>
            <Info size={22} />
            <strong>More Details</strong>
            <ChevronRight size={22} />
          </div>
        </section>

        <section className={styles.mobileDetailNotes}>
          <div className={styles.mobileDetailNotesHeader}>
            <span>
              <CalendarDays size={20} />
              Notes
            </span>
            <span>
              <ReceiptText size={20} />
              Add receipt
            </span>
          </div>
          <p>
            <FileText size={20} />
            {activeTransaction.note ||
              'Something about this transaction you would like to recall later?'}
          </p>
        </section>
      </div>
    );
  }

  return (
    <div className={styles.mobileTxnContainer}>
      {groupedTransactions.map((group) => (
        <section key={group.key} className={styles.mobileTxnGroup}>
          <div className={styles.mobileDateHeader}>
            <span>{group.label}</span>
          </div>
          <div className={styles.mobileTxnCards}>
            {group.transactions.map((card) => {
              return (
                <button
                  type="button"
                  key={card.txn.id ?? `${card.txn.date}-${card.index}`}
                  className={`${styles.mobileTxnCard} ${
                    selectedTransactionId === card.txn.id ? styles.selected : ''
                  }`}
                  onClick={() => {
                    setActiveIndex(card.index);
                    onSelectTransaction(card.index, card.txn);
                  }}>
                  <div className={styles.mobileTxnTopRow}>
                    <span className={styles.mobileTxnPayee}>
                      {card.txn.payeeName ||
                        card.txn.accountName ||
                        'Transaction'}
                    </span>
                    <span className={styles.mobileTxnDate}>
                      {card.cardDateLabel}
                    </span>
                  </div>
                  <div className={styles.mobileTxnBottomRow}>
                    <span
                      className={`${styles.mobileTxnAmount} ${
                        card.isInflow ? styles.mobileTxnInflow : ''
                      }`}>
                      {card.isInflow ? '+' : '-'}{' '}
                      {formatAmount(Math.abs(card.amount))}
                      {card.whole !== undefined && (
                        <span className={styles.wholeAmount}> of {formatAmount(Math.abs(card.whole))}</span>
                      )}
                    </span>
                    <span className={styles.mobileTxnCategory}>
                      {/* <Banknote size={18} /> */}
                      {categoryLabel(card.txn.categoryName, card.txn.categoryParts) || 'Uncategorized'}
                    </span>
                  </div>
                  {showAccountName && card.txn.accountName && (
                    <div className={styles.mobileTxnAccount}>
                      <MobileAccount txn={card.txn} />
                    </div>
                  )}
                </button>
              );
            })}
          </div>
        </section>
      ))}
    </div>
  );
}
