import { useMemo } from 'react';
import { formatBudgetAmount } from '@/utils/format';
import { worth } from '../accountGroups';
import type { Account } from '../types/account.types';
import styles from './AccountStats.module.css';

export function AccountStats({ accounts }: { accounts: Account[] }) {
  const stats = useMemo(() => {
    let assets = 0;
    let debts = 0;
    let netWorth = 0;
    for (const account of accounts) {
      const balance = worth(account);
      assets += Math.max(balance, 0);
      debts += Math.min(balance, 0);
      netWorth += balance;
    }
    return [
      ['Assets', assets],
      ['Debts', debts],
      ['Net worth', netWorth],
    ] as const;
  }, [accounts]);

  return (
    <dl className={styles.stats}>
      {stats.map(([label, amount]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd className={amount < 0 ? styles.negative : undefined}>{formatBudgetAmount(amount)}</dd>
        </div>
      ))}
    </dl>
  );
}
