import type { ReactNode } from 'react';
import { Plus } from '@phosphor-icons/react';
import styles from './AIList.module.css';

interface AIGroupProps {
  title: string;
  description: string;
  count: number;
  /** The button that adds one, or false when there's none to show. */
  action: ReactNode;
  children: ReactNode;
}

/** The keys, or the models of one kind, under a heading. */
export function AIGroup({ title, description, count, action, children }: AIGroupProps) {
  return (
    <section className={styles.group}>
      <header className={styles.groupHeader}>
        <div className={styles.groupTitle}>
          <h4>
            {title}
            {count > 0 && <span className={styles.count}>{count}</span>}
          </h4>
          <p>{description}</p>
        </div>
        {action}
      </header>
      {children}
    </section>
  );
}

interface AddButtonProps {
  disabled?: boolean;
  title?: string;
  onClick: () => void;
  children: ReactNode;
}

export function AddButton({ children, ...props }: AddButtonProps) {
  return (
    <button type="button" className={styles.secondaryButton} {...props}>
      <Plus size={14} weight="bold" aria-hidden="true" />
      {children}
    </button>
  );
}

interface RowIconButtonProps {
  label: string;
  title: string;
  icon: ReactNode;
  danger?: boolean;
  disabled?: boolean;
  onClick: () => void;
}

export function RowIconButton({ label, icon, danger, ...props }: RowIconButtonProps) {
  return (
    <button
      type="button"
      className={`${styles.iconButton} ${danger ? styles.danger : ''}`}
      aria-label={label}
      {...props}
    >
      {icon}
    </button>
  );
}
