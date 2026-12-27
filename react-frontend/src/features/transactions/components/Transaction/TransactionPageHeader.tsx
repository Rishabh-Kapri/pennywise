import { ArrowsLeftRightIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { formatBudgetAmount } from '@/utils/format';
import type { FilteredTotals } from '../../hooks/useFilteredTotals';
import { FilteredTotal } from './FilteredTotal';
import styles from './TransactionPageHeader.module.css';

interface Props {
  isFiltered: boolean;
  filteredTotals: FilteredTotals | null;
}

export function TransactionPageHeader({ isFiltered, filteredTotals }: Props) {
  const budgetName = useAppSelector(selectSelectedBudget)?.name;
  const balance = useAppSelector((state) =>
    state.accounts.allAccounts.reduce((sum, account) => sum + (account?.balance ?? 0), 0),
  );

  return (
    <header className={styles.pageTop}>
      <div className={styles.titleBlock}>
        <span className={styles.titleIcon}>
          <ArrowsLeftRightIcon size={22} weight="bold" />
        </span>
        <div className={styles.titleText}>
          <span className={styles.titleEyebrow}>{budgetName || 'All accounts'}</span>
          <h1>Transactions</h1>
        </div>
      </div>
      <dl className={styles.pageStats}>
        {isFiltered ? (
          <FilteredTotal totals={filteredTotals} />
        ) : (
          <div>
            <dt>Net balance</dt>
            <dd className={balance < 0 ? styles.negative : undefined}>{formatBudgetAmount(balance)}</dd>
          </div>
        )}
      </dl>
    </header>
  );
}
