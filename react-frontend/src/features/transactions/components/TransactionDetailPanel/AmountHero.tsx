import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Segmented } from '@/components/common';
import { TransactionStatus, type Transaction } from '../../types/transaction.types';
import { isMoneyIn } from '../../utils/amount';
import styles from './AmountHero.module.css';

const statusLabels: Record<string, string> = {
  [TransactionStatus.MANUAL]: 'Manual',
  [TransactionStatus.APPROVED]: 'Approved',
  [TransactionStatus.UNAPPROVED]: 'Needs review',
  [TransactionStatus.REJECTED]: 'Rejected',
};

function StatusBadge({ status }: { status: Transaction['status'] }) {
  if (!status) return null;
  return <span className={`${styles.status} ${styles[`status${status}`]}`}>{statusLabels[status] ?? status}</span>;
}

/** The big amount at the top of the panel, editable in place, with its direction. */
export function AmountHero({
  txn,
  onChange,
  isNew = false,
}: {
  txn: Transaction;
  onChange: (changes: Partial<Transaction>) => void;
  /** An amount to type: focused, with no status yet. */
  isNew?: boolean;
}) {
  const isInflow = isMoneyIn(txn);
  const key = isInflow ? 'inflow' : 'outflow';
  const amount = Number(txn[key]) || 0;
  // keep the typed text so "12." or "0.5" survive while typing
  const [draft, setDraft] = useState(amount ? String(amount) : '');
  const [isEditing, setIsEditing] = useState(false);
  const inputRef = useRef<HTMLInputElement | null>(null);
  // grouped (1,089) to read, raw while typing
  const shown = isEditing ? draft : amount ? amount.toLocaleString('en-IN', { maximumFractionDigits: 2 }) : '';

  useEffect(() => {
    setDraft((current) => ((Number(current) || 0) === amount ? current : amount ? String(amount) : ''));
  }, [amount]);

  // select once the raw number has replaced the grouped one, before any typing
  useLayoutEffect(() => {
    if (isEditing) inputRef.current?.select();
  }, [isEditing]);

  const setDirection = (nextInflow: boolean) => {
    if (nextInflow === isInflow) return;
    onChange(nextInflow ? { inflow: amount, outflow: null } : { outflow: amount, inflow: null });
  };

  return (
    <>
      <div className={styles.top}>
        <Segmented
          label="Direction"
          size="md"
          value={isInflow ? 'in' : 'out'}
          onChange={(value) => setDirection(value === 'in')}
          options={[
            { value: 'out', label: 'Spent' },
            { value: 'in', label: 'Received' },
          ]}
        />
        {!isNew && <StatusBadge status={txn.status} />}
      </div>
      <label className={`${styles.amount} ${isInflow ? styles.inflow : ''}`}>
        <span className={styles.prefix} aria-hidden="true">
          {isInflow ? '+' : '−'}₹
        </span>
        <input
          ref={inputRef}
          type="text"
          inputMode="decimal"
          placeholder="0"
          aria-label={isInflow ? 'Amount received' : 'Amount spent'}
          className={styles.input}
          style={{ width: `${Math.max(shown.length, 1) + 0.6}ch` }}
          value={shown}
          autoFocus={isNew}
          onFocus={() => {
            setIsEditing(true);
            setDraft(amount ? String(amount) : '');
          }}
          onBlur={() => setIsEditing(false)}
          onChange={(event) => {
            // digits and one decimal point
            const text = event.target.value.replace(/[^\d.]/g, '').replace(/(\..*)\./g, '$1');
            setDraft(text);
            onChange({ [key]: Number(text) || 0 });
          }}
        />
      </label>
    </>
  );
}
