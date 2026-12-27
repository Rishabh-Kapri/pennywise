import { useCallback, useEffect, useState } from 'react';
import { ReceiptIcon } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { apiClient, errorMessage } from '@/utils';
import { applyLabel, RECEIPT_POLL_MS, sharedNote, suggestedParts, type ReceiptItem, type ReceiptView } from '../../receipt';
import { rupees } from '../../split';
import type { Transaction } from '../../types/transaction.types';
import { useSplit } from './useSplit';
import styles from './ReceiptSplit.module.css';

/** The latest reading of a payment's receipts, followed while one is being read. */
function useReceipt(transactionId: string) {
  const [view, setView] = useState<ReceiptView | null>(null);
  const path = `transactions/${transactionId}/receipt`;

  const load = useCallback(async () => {
    try {
      setView(await apiClient.get<ReceiptView>(path));
    } catch {
      // the receipt itself still shows; the next look may work
    }
  }, [path]);

  useEffect(() => {
    void load();
  }, [load]);

  const reading = view?.status === 'reading';
  useEffect(() => {
    if (!reading) return;
    const timer = window.setInterval(() => void load(), RECEIPT_POLL_MS);
    return () => window.clearInterval(timer);
  }, [reading, load]);

  const read = async () => {
    setView({ status: 'reading' });
    try {
      setView(await apiClient.post<ReceiptView, object>(path, {}));
    } catch (err) {
      setView({ status: 'failed', error: errorMessage(err, "The receipt couldn't be read. Try again.") });
    }
  };
  return { view, read };
}

function Items({ items }: { items: ReceiptItem[] }) {
  return (
    <ul className={styles.items}>
      {items.map((item, index) => (
        <li key={index} className={styles.item}>
          <span>{item.name}</span>
          <span className={styles.number}>{rupees(item.amount)}</span>
        </li>
      ))}
    </ul>
  );
}

/** Reads the receipts attached to a payment and offers the split they suggest. Nothing is saved here. */
export function ReceiptSplit({ txn, onChange }: { txn: Transaction; onChange: (changes: Partial<Transaction>) => void }) {
  const { canSplit, total, change, nameOf } = useSplit(txn, onChange);
  const { view, read } = useReceipt(txn.id ?? '');
  if (!canSplit || total > 0 || !view) return null;

  const suggestion = view.status === 'ready' ? view.suggestion : undefined;
  if (!suggestion) {
    const reading = view.status === 'reading';
    return (
      <div className={styles.start}>
        <Button variant="secondary" size="sm" onClick={() => void read()} disabled={reading}>
          <ReceiptIcon size={14} />
          {reading ? 'Reading the receipt…' : 'Suggest a split'}
        </Button>
        {view.error && (
          <p className={styles.problem} role="status">
            {view.error}
          </p>
        )}
      </div>
    );
  }

  const label = applyLabel(suggestion, txn, nameOf);
  const note = sharedNote(suggestion);
  return (
    <section className={styles.card} aria-label="Split from the receipt">
      <header className={styles.header}>
        <span className={styles.title}>{suggestion.shop || 'From the receipt'}</span>
        <Button variant="ghost" size="sm" onClick={() => void read()}>
          Read again
        </Button>
      </header>
      {suggestion.problem ? (
        <>
          <p className={styles.problem} role="status">
            {suggestion.problem}
          </p>
          <Items items={suggestion.items ?? []} />
        </>
      ) : (
        <>
          <ul className={styles.parts}>
            {suggestion.parts.map((part) => (
              <li key={part.categoryId ?? 'none'}>
                <div className={styles.part}>
                  <span>{part.categoryId ? (nameOf(part.categoryId) ?? 'Category') : 'No matching category'}</span>
                  <span className={styles.number}>{rupees(part.amount)}</span>
                </div>
                <Items items={part.items} />
              </li>
            ))}
          </ul>
          {note && <p className={styles.note}>{note}</p>}
          {label && (
            <Button variant="secondary" size="sm" className={styles.use} onClick={() => change(suggestedParts(suggestion))}>
              {label}
            </Button>
          )}
        </>
      )}
    </section>
  );
}
