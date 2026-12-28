import {
  ArrowLeft,
  CalendarDots as CalendarDays,
  CaretLeft as ChevronLeft,
  CaretRight as ChevronRight,
  FileText,
  Info,
  PencilLine,
  Receipt as ReceiptText,
} from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { describeParts, isSplit } from '../../split';
import type { Transaction } from '../../types/transaction.types';
import { transactionNet } from '../../utils/amount';
import { formatAmount } from '@/utils/format';
import { MobileAccount } from './MobileAccount';
import { dateLabel } from './dateLabel';
import styles from './MobileTransactionDetail.module.css';

interface Props {
  txn: Transaction;
  onBack: () => void;
  /** Left out at that end of the list. */
  onPrevious?: () => void;
  onNext?: () => void;
}

export function MobileTransactionDetail({ txn, onBack, onPrevious, onNext }: Props) {
  const categories = useAppSelector((state) => state.categories.allCategories);
  const amount = transactionNet(txn);
  const isInflow = amount > 0;

  return (
    <div className={styles.detail}>
      <div className={styles.nav}>
        <button
          type="button"
          className={styles.iconButton}
          aria-label="Back to transactions"
          onClick={onBack}>
          <ArrowLeft size={24} />
        </button>
        <div className={styles.stepper}>
          <button
            type="button"
            className={styles.iconButton}
            aria-label="Previous transaction"
            disabled={!onPrevious}
            onClick={onPrevious}>
            <ChevronLeft size={24} />
          </button>
          <button
            type="button"
            className={styles.iconButton}
            aria-label="Next transaction"
            disabled={!onNext}
            onClick={onNext}>
            <ChevronRight size={24} />
          </button>
        </div>
      </div>

      <section className={styles.hero}>
        <div
          className={`${styles.amount} ${
            isInflow ? styles.inflow : ''
          }`}>
          {isInflow ? '+' : '-'}{' '}
          {formatAmount(Math.abs(amount))}
        </div>
        <div className={styles.category}>
          {isSplit(txn.categoryParts)
            ? describeParts(txn.categoryParts, (id) => categories.find((c) => c.id === id)?.name)
            : txn.categoryName || 'Uncategorized'}
        </div>
      </section>

      <section className={styles.metaGrid}>
        <div>
          <span>From</span>
          <strong>
            <MobileAccount txn={txn} />
          </strong>
        </div>
        <div>
          <span>On</span>
          <strong>{dateLabel(txn, {
              weekday: 'short',
              month: 'short',
              day: 'numeric',
              year: '2-digit',
            })}</strong>
        </div>
      </section>

      <section className={styles.panel}>
        <div className={styles.row}>
          <PencilLine size={22} />
          <div>
            <span>Paid to</span>
            <strong>{txn.payeeName || 'Transaction'}</strong>
          </div>
          <ChevronRight size={22} />
        </div>
      </section>

      <section className={styles.panel}>
        <div className={styles.row}>
          <Info size={22} />
          <strong>More Details</strong>
          <ChevronRight size={22} />
        </div>
      </section>

      <section className={styles.notes}>
        <div className={styles.notesHeader}>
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
          {txn.note ||
            'Something about this transaction you would like to recall later?'}
        </p>
      </section>
    </div>
  );
}
