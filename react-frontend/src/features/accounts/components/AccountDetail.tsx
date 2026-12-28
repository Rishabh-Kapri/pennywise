import { EditOnly } from '@/features/sharing/EditOnly';
import { PencilSimple } from '@phosphor-icons/react';
import { IconButton, Pill } from '@/components/common';
import Statements from '@/features/statements/components/Statements';
import { Transaction } from '@/features/transactions/components/Transaction/Transaction';
import { formatDate } from '@/utils/date.utils';
import { formatBudgetAmount } from '@/utils/format';
import { typeName, worth } from '../accountGroups';
import type { Account } from '../types/account.types';
import { AssetValues } from './AssetValues';
import { BankLogo } from './BankLogo/BankLogo';
import styles from './AccountDetail.module.css';

function formatAdded(date: string) {
  const parsed = new Date(date);
  return Number.isNaN(parsed.getTime())
    ? date
    : formatDate(parsed, { day: 'numeric', month: 'short', year: 'numeric' }, 'en-IN');
}

interface Props {
  account: Account & { id: string };
  budgetId: string | undefined;
  /** Credit cards only: show the statements instead of the transactions. */
  showStatements: boolean;
  onShowStatements: (show: boolean) => void;
  onEdit: () => void;
  onValuesSaved: () => void;
}

/** The selected account: who it is, what it is worth, and its transactions or statements. */
export function AccountDetail({ account, budgetId, showStatements, onShowStatements, onEdit, onValuesSaved }: Props) {
  const balance = worth(account);
  const isCard = account.type === 'creditCard';

  return (
    <div className={styles.detail}>
      <header className={styles.accountHeader}>
        <div className={styles.headerIdentity}>
          <BankLogo name={account.name} bank={account.bank} type={account.type} size="lg" />
          <div className={styles.headerText}>
            <span className={styles.eyebrow}>
              {typeName(account.type)}
              {account.suffix && <> · ••{account.suffix}</>}
              {account.closed && <Pill size="sm">Closed</Pill>}
              {account.createdAt && <> · Added {formatAdded(account.createdAt)}</>}
            </span>
            <h2 className={styles.accountTitle}>{account.name}</h2>
          </div>
          <EditOnly><IconButton
            label={`Edit ${account.name}`}
            variant="secondary"
            size="sm"
            className={styles.editAccount}
            title="Edit account"
            icon={<PencilSimple size={16} weight="bold" />}
            onClick={onEdit}
          /></EditOnly>
        </div>
        <div className={styles.headerBalance}>
          <span className={styles.eyebrow}>{account.value === undefined ? 'Balance' : 'Value'}</span>
          <strong className={`${styles.heroAmount} ${balance < 0 ? styles.negative : ''}`}>
            {formatBudgetAmount(balance)}
          </strong>
        </div>
      </header>

      {isCard && (
        <nav className={styles.detailTabs} aria-label="Credit card account views">
          <button
            type="button"
            aria-current={showStatements ? undefined : 'page'}
            onClick={() => onShowStatements(false)}>
            Transactions
          </button>
          <button
            type="button"
            aria-current={showStatements ? 'page' : undefined}
            onClick={() => onShowStatements(true)}>
            Statements
          </button>
        </nav>
      )}

      {account.type === 'asset' && <AssetValues key={account.id} account={account} onSaved={onValuesSaved} />}
      <div className={styles.transactions}>
        {isCard && showStatements ? (
          <Statements key={`${budgetId}:${account.id}`} accountId={account.id} accountName={account.name} />
        ) : (
          <Transaction key={`${budgetId}:${account.id}`} accountId={account.id} />
        )}
      </div>
    </div>
  );
}
