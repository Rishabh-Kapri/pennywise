import type { ReactNode } from 'react';
import styles from './StatusPill.module.css';

/** Status always pairs an icon with its label. */
export function StatusPill({ tone, children }: { tone: 'good' | 'warning'; children: ReactNode }) {
  return <span className={`${styles.pill} ${styles[tone]}`}>{children}</span>;
}
