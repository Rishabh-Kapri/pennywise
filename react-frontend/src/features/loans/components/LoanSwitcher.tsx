import { EditOnly } from '@/features/sharing/EditOnly';
import { PlusIcon } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import type { Account } from '@/features/accounts/types/account.types';
import styles from './LoanSwitcher.module.css';

interface Props {
  openLoans: Account[];
  settledLoans: Account[];
  selected: Account | null;
  onSelect: (accountId: string) => void;
  onAdd: () => void;
}

/**
 * Picks the loan to show. The sidebar deep-links here, but the section has to
 * stand on its own when opened from Settings.
 */
export function LoanSwitcher({ openLoans, settledLoans, selected, onSelect, onAdd }: Props) {
  const pills = (accounts: Account[]) => (
    <div className={styles.accountSwitcher}>
      {accounts.map((account) => (
        <button
          key={account.id}
          type="button"
          className={account.id === selected?.id ? styles.accountPillActive : styles.accountPill}
          onClick={() => account.id && onSelect(account.id)}
        >
          {account.name}
        </button>
      ))}
    </div>
  );

  return (
    <>
      <div className={styles.switcherRow}>
        {openLoans.length > 0 && openLoans.length + settledLoans.length > 1 && pills(openLoans)}
        <EditOnly><Button variant="secondary" size="sm" onClick={onAdd}>
          <PlusIcon size={16} /> Add a loan
        </Button></EditOnly>
      </div>
      {settledLoans.length > 0 && (
        <details className={styles.settled} open={selected?.closed || undefined}>
          <summary>Settled · {settledLoans.length}</summary>
          {pills(settledLoans)}
        </details>
      )}
    </>
  );
}
