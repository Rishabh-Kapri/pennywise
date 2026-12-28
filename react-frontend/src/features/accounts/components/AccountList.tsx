import { useEffect, useRef } from 'react';
import { CaretRight } from '@phosphor-icons/react';
import { formatBudgetAmount } from '@/utils/format';
import { type AccountGroup, typeName, worth } from '../accountGroups';
import type { Account } from '../types/account.types';
import { BankLogo } from './BankLogo/BankLogo';
import styles from './AccountList.module.css';

interface Props {
  groups: AccountGroup[];
  selectedId: string | undefined;
  /** Groups the user opened or closed, by type. The others show their default. */
  expanded: Record<string, boolean>;
  onToggle: (type: string, expanded: boolean) => void;
  onSelect: (accountId: string) => void;
}

export function AccountList({ groups, selectedId, expanded, onToggle, onSelect }: Props) {
  // On phones the list is a horizontal strip; keep the selected card on screen.
  const listRef = useRef<HTMLElement>(null);
  useEffect(() => {
    listRef.current
      ?.querySelector('[aria-current="true"]')
      ?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }, [selectedId]);

  return (
    <nav ref={listRef} className={styles.accountList} aria-label="Accounts">
      {groups.map((group) => {
        const isExpanded = expanded[group.type] ?? group.type !== 'hidden';
        const balance = group.accounts.reduce((sum, account) => sum + worth(account), 0);
        return (
          <section
            key={group.type}
            className={`${styles.group} ${group.type === 'hidden' ? styles.hiddenGroup : ''}`}
            aria-labelledby={`account-group-${group.type}`}>
            <h2 id={`account-group-${group.type}`} className={styles.groupHeading}>
              <button
                type="button"
                className={styles.groupToggle}
                aria-expanded={isExpanded}
                aria-controls={`account-list-${group.type}`}
                onClick={() => onToggle(group.type, !isExpanded)}>
                <CaretRight size={13} weight="bold" className={`${styles.caret} ${isExpanded ? styles.caretOpen : ''}`} />
                <span className={styles.groupLabel}>{group.name}</span>
                <span className={styles.groupCount}>{group.accounts.length}</span>
                <span
                  className={`${styles.groupBalance} ${balance < 0 ? styles.negative : ''}`}
                  title="Combined account balance">
                  {formatBudgetAmount(balance)}
                </span>
              </button>
            </h2>
            <div id={`account-list-${group.type}`} className={styles.groupAccounts} hidden={!isExpanded}>
              {group.accounts.map((account) => (
                <AccountRow
                  key={account.id}
                  account={account}
                  isSelected={account.id === selectedId}
                  onSelect={onSelect}
                />
              ))}
            </div>
          </section>
        );
      })}
    </nav>
  );
}

function AccountRow({
  account,
  isSelected,
  onSelect,
}: {
  account: Account;
  isSelected: boolean;
  onSelect: Props['onSelect'];
}) {
  const amount = worth(account);
  return (
    <button
      type="button"
      title={account.name}
      className={`${styles.accountRow} ${isSelected ? styles.selected : ''}`}
      aria-current={isSelected ? 'true' : undefined}
      onClick={() => account.id && onSelect(account.id)}>
      <BankLogo name={account.name} bank={account.bank} type={account.type} />
      <span className={styles.accountIdentity}>
        <span className={styles.accountName}>{account.name}</span>
        <small>{typeName(account.type)}{account.suffix ? ` · ••${account.suffix}` : ''}{account.closed ? ' · Hidden' : ''}</small>
      </span>
      <span className={`${styles.accountBalance} ${amount < 0 ? styles.negative : ''}`}>
        {formatBudgetAmount(amount)}
      </span>
    </button>
  );
}
