import type { MonthGroupStats } from '../../types/transaction.types';
import { formatBudgetAmount } from '@/utils/format';
import styles from './MonthHeader.module.css';

interface Props {
  label: string;
  stats: MonthGroupStats;
  /** Pinned over the list while the month's own header is scrolled away. */
  sticky?: boolean;
}

export function MonthHeader({ label, stats, sticky = false }: Props) {
  const count = `${stats.count} transaction${stats.count !== 1 ? 's' : ''}`;

  return (
    <div className={sticky ? styles.sticky : styles.header}>
      <span className={styles.label}>{label}</span>
      <span className={styles.stats}>
        {sticky ? <span className={styles.stickyCount}>{count}</span> : count}
        {stats.totalOutflow > 0 && (
          <span className={styles.outflow}>-{formatBudgetAmount(stats.totalOutflow)}</span>
        )}
        {stats.totalInflow > 0 && <span className={styles.inflow}>+{formatBudgetAmount(stats.totalInflow)}</span>}
      </span>
    </div>
  );
}
