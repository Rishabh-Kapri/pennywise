import type { FilteredTotals } from '../../hooks/useFilteredTotals';
import { formatBudgetAmount, formatPoints } from '@/utils/format';
import styles from './TransactionPageHeader.module.css';

/** The filtered results' net; hover or focus shows money in and out. Null totals are still loading. */
export function FilteredTotal({ totals }: { totals: FilteredTotals | null }) {
  const net = totals ? totals.inflow - totals.outflow : 0;

  return (
    <div className={styles.filteredStat} tabIndex={0} aria-describedby="filtered-total-breakdown">
      <dt>Filtered total</dt>
      <dd className={net < 0 ? styles.negative : undefined}>{totals ? formatBudgetAmount(net) : '…'}</dd>
      {totals?.rewardPoints !== undefined && <dd className={styles.pointsStat}>{formatPoints(totals.rewardPoints)}</dd>}
      {totals && (
        <div id="filtered-total-breakdown" role="tooltip" className={styles.totalsTooltip}>
          <div className={styles.totalsLine}>
            <span>Inflow</span>
            <span className={styles.inflow}>+{formatBudgetAmount(totals.inflow)}</span>
          </div>
          <div className={styles.totalsLine}>
            <span>Outflow</span>
            <span className={styles.outflow}>−{formatBudgetAmount(totals.outflow)}</span>
          </div>
          <div className={`${styles.totalsLine} ${styles.totalsDivided}`}>
            <span>Net</span>
            <span>{formatBudgetAmount(net)}</span>
          </div>
          {totals.rewardPoints !== undefined && (
            <div className={`${styles.totalsLine} ${styles.totalsDivided}`}>
              <span>Reward points</span>
              <span>{formatPoints(totals.rewardPoints)}</span>
            </div>
          )}
          <p className={styles.totalsCount}>
            {totals.count} {totals.count === 1 ? 'transaction' : 'transactions'}
            {totals.rewardPoints !== undefined && ` · points from the ${totals.rewardPointsCount} on a card statement`}
          </p>
        </div>
      )}
    </div>
  );
}
