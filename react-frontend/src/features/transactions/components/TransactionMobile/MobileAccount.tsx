import { AccountLogo } from '@/features/accounts/components/BankLogo/AccountLogo';
import type { Transaction } from '../../types/transaction.types';
import styles from './MobileAccount.module.css';

export function MobileAccount({ txn }: { txn: Transaction }) {
  return (
    <span className={styles.account}>
      <AccountLogo accountId={txn.accountId} name={txn.accountName} size="xs" />
      <span>{txn.accountName || 'Account'}</span>
    </span>
  );
}
