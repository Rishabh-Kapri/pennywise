import { CaretDown, CaretUp, Plus } from '@phosphor-icons/react';
import { useState, type ReactNode } from 'react';
import { Button } from '@/components/common';
import type { ExpectedTransaction } from './useExpectedPayments';
import styles from './Owed.module.css';

/** The small form bills, card EMIs and money owed are added and edited with. */
export function EntryForm({
  busy,
  valid,
  onSave,
  onCancel,
  onSaved = onCancel,
  cancelLabel = 'Cancel',
  children,
}: {
  busy: boolean;
  valid: boolean;
  onSave: () => Promise<boolean>;
  onCancel: () => void;
  onSaved?: () => void;
  cancelLabel?: string;
  children: ReactNode;
}) {
  return (
    <form
      className={styles.form}
      onSubmit={(e) => {
        e.preventDefault();
        if (valid) void onSave().then((saved) => saved && onSaved());
      }}
    >
      {children}
      <div className={`${styles.actions} ${styles.wide}`}>
        <Button type="submit" size="sm" disabled={busy || !valid}>
          Save
        </Button>
        <Button size="sm" variant="ghost" disabled={busy} onClick={onCancel}>
          {cancelLabel}
        </Button>
      </div>
    </form>
  );
}

export function Progress({ done, total }: { done: number; total: number }) {
  return (
    <div className={styles.track}>
      <span style={{ width: `${Math.min(100, (done / total) * 100)}%` }} />
    </div>
  );
}

/** The page's total and its "Add" button. */
export function PageHead({
  total,
  note,
  addLabel,
  onAdd,
}: {
  total: string;
  note: string;
  addLabel: string;
  /** Left out while the form is open. */
  onAdd?: () => void;
}) {
  return (
    <div className={styles.row}>
      <div>
        <div className={styles.total}>{total}</div>
        <div className={styles.muted}>{note}</div>
      </div>
      {onAdd && (
        <Button size="sm" onClick={onAdd}>
          <Plus size={16} />{addLabel}
        </Button>
      )}
    </div>
  );
}

export function LoadError({ error, retry }: { error?: string | null; retry: () => void }) {
  if (!error) return null;
  return (
    <div role="alert" className={styles.row}>
      {error}
      <Button size="sm" variant="ghost" onClick={retry}>
        Retry
      </Button>
    </div>
  );
}

/** Finished entries, behind a button. */
export function PastList<T>({
  items,
  word,
  hide = `Hide ${word}`,
  render,
  wrap = (rows) => rows,
}: {
  items: T[];
  word: string;
  hide?: string;
  render: (item: T) => ReactNode;
  /** What the entries sit in. */
  wrap?: (rows: ReactNode) => ReactNode;
}) {
  const [shown, setShown] = useState(false);
  return (
    <>
      {items.length > 0 && (
        <Button size="sm" variant="ghost" aria-expanded={shown} onClick={() => setShown(!shown)}>
          {shown ? <CaretUp size={16} /> : <CaretDown size={16} />}
          {shown ? hide : `Show ${items.length} ${word}`}
        </Button>
      )}
      {shown && items.length > 0 && wrap(items.map(render))}
    </>
  );
}

/** The transactions that could match an entry, loaded each time it opens. */
export function FoundList({
  found,
  none,
  render,
  onClose,
}: {
  found?: ExpectedTransaction[];
  none: string;
  render: (transaction: ExpectedTransaction) => ReactNode;
  onClose: () => void;
}) {
  return (
    <>
      {!found && <span className={styles.muted}>Looking…</span>}
      {found?.length === 0 && <span className={styles.muted}>{none}</span>}
      {found?.map(render)}
      <div className={styles.actions}>
        <Button size="sm" variant="ghost" onClick={onClose}>
          Close
        </Button>
      </div>
    </>
  );
}
