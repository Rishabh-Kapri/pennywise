import type { ReactNode } from 'react';
import type { Icon } from '@phosphor-icons/react';
import styles from './WatchList.module.css';

/** What Pennywise is watching for: one panel, a row each. */
export function WatchList({ children }: { children: ReactNode }) {
  return <div className={styles.list}>{children}</div>;
}

/** One thing being watched: what it is, where it stands, and the answer it waits for. */
export function WatchRow({
  icon: RowIcon,
  label,
  title,
  text,
  asks,
  aside,
  open,
  onToggle,
  children,
}: {
  icon: Icon;
  /** Names the row for a screen reader. */
  label: string;
  title: string;
  text: ReactNode;
  /** It waits for an answer, so it stands out. */
  asks?: boolean;
  /** The date or the buttons at the end. */
  aside?: ReactNode;
  open?: boolean;
  /** Left out for a row with nothing more to open. */
  onToggle?: () => void;
  children?: ReactNode;
}) {
  const words = (
    <>
      <span className={styles.title}>{title}</span>
      <span className={styles.text}>{text}</span>
    </>
  );
  return (
    <section className={styles.row} aria-label={label} data-asks={asks || undefined}>
      <RowIcon size={20} className={styles.icon} aria-hidden />
      <div className={styles.words} aria-live="polite">
        {onToggle ? (
          <button type="button" className={styles.toggle} aria-expanded={open} onClick={onToggle}>
            {words}
          </button>
        ) : (
          words
        )}
      </div>
      {aside && <div className={styles.aside}>{aside}</div>}
      {children && <div className={styles.more}>{children}</div>}
    </section>
  );
}

/** A date, or how late it is. */
export function When({ late, children }: { late?: boolean; children: ReactNode }) {
  return (
    <span className={styles.when} data-late={late || undefined}>
      {children}
    </span>
  );
}
