import { useState, type ReactNode } from 'react';
import { CaretRight } from '@phosphor-icons/react';
import styles from './TryItOut.module.css';

/** A line that opens on what is behind it. */
export function Fold({ label, children }: { label: ReactNode; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <button type="button" className={styles.fold} aria-expanded={open} onClick={() => setOpen(!open)}>
        <CaretRight size={14} className={open ? styles.caretOpen : styles.caret} />
        <span>{label}</span>
      </button>
      {open && <div className={styles.foldBody}>{children}</div>}
    </div>
  );
}
