import { useCallback, useEffect, useState } from 'react';
import { ReceiptIcon } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { apiClient, errorMessage } from '@/utils';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { applyLabel, ASK_NOTE, itemPath, partName, RECEIPT_POLL_MS, sharedNote, suggestedParts, type ReceiptItem, type ReceiptView } from '../../receipt';
import { useCanEdit } from '@/features/sharing/useCanEdit';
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

  const [moveError, setMoveError] = useState('');
  const move = async (item: ReceiptItem, categoryId: string) => {
    setMoveError('');
    try {
      setView(await apiClient.put<ReceiptView, object>(itemPath(transactionId, item), { name: item.name, categoryId }));
    } catch (err) {
      setMoveError(errorMessage(err, "The item couldn't be moved. Try again."));
      void load();
    }
  };
  return { view, read, move, moveError };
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

/** An item in its category. Clicking it offers another one. */
function MovableItem({ item, categoryId, onMove }: { item: ReceiptItem; categoryId: string | null; onMove: (categoryId: string) => void }) {
  const [moving, setMoving] = useState(false);
  return (
    <li>
      <div className={styles.item}>
        <button
          type="button"
          className={styles.move}
          title="Change category"
          aria-expanded={moving || Boolean(item.ask)}
          onClick={() => setMoving((now) => !now)}
        >
          {item.name}
        </button>
        <span className={styles.number}>{rupees(item.amount)}</span>
      </div>
      {item.ask && <p className={styles.note}>{ASK_NOTE}</p>}
      {(moving || item.ask) && (
        <div className={styles.picker}>
          <CategoryDropdown
            variant="form"
            required
            autoFocus={moving}
            placeholder="Choose a category"
            value=""
            exclude={categoryId ? [categoryId] : []}
            onClick={(id) => {
              setMoving(false);
              onMove(id);
            }}
          />
        </div>
      )}
    </li>
  );
}

/** Reads the receipts attached to a payment and offers the split they suggest. Nothing is saved here. */
export function ReceiptSplit({ txn, onChange }: { txn: Transaction; onChange: (changes: Partial<Transaction>) => void }) {
  const { canSplit, total, change, nameOf } = useSplit(txn, onChange);
  const canEdit = useCanEdit();
  const { view, read, move, moveError } = useReceipt(txn.id ?? '');
  if (!canSplit || total > 0 || !view) return null;

  const suggestion = view.status === 'ready' ? view.suggestion : undefined;
  if (!suggestion) {
    if (!canEdit) return null;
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
        {canEdit && (
          <Button variant="ghost" size="sm" onClick={() => void read()}>
            Read again
          </Button>
        )}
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
                  <span>{partName(part, nameOf)}</span>
                  <span className={styles.number}>{rupees(part.amount)}</span>
                </div>
                {!canEdit ? (
                  <Items items={part.items} />
                ) : (
                  <ul className={styles.items}>
                    {part.items.map((item) => (
                      <MovableItem key={item.line} item={item} categoryId={part.categoryId} onMove={(id) => void move(item, id)} />
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ul>
          {note && <p className={styles.note}>{note}</p>}
          {moveError && (
            <p className={styles.problem} role="alert">
              {moveError}
            </p>
          )}
          {canEdit && label && (
            <Button variant="secondary" size="sm" className={styles.use} onClick={() => change(suggestedParts(suggestion))}>
              {label}
            </Button>
          )}
        </>
      )}
    </section>
  );
}
