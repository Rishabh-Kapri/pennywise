import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Plus } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { saveOpeningAccount } from '@/app/startupRequests';
import { Button } from '@/components/common';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { LoadingState } from '@/utils';
import { groupAccounts } from '../accountGroups';
import { fetchAllAccounts } from '../store/accountSlice';
import type { Account } from '../types/account.types';
import { AccountDetail } from './AccountDetail';
import { AccountFormModal } from './AccountFormModal';
import { AccountList } from './AccountList';
import { AccountStats } from './AccountStats';
import styles from './Accounts.module.css';

export default function Accounts() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const selectedBudget = useAppSelector(selectSelectedBudget);
  const { allAccounts, loading, error } = useAppSelector((state) => state.accounts);
  const [searchParams, setSearchParams] = useSearchParams();
  const [showNewAccount, setShowNewAccount] = useState(false);
  const [editingAccount, setEditingAccount] = useState<Account | null>(null);
  const [expandedGroups, setExpandedGroups] = useState<Record<string, boolean>>({});
  const requestedAccountId = searchParams.get('account');
  const showStatements = searchParams.get('view') === 'statements';
  const accounts = allAccounts.filter((account) => !account.deleted && account.budgetId === selectedBudget?.id);
  const accountGroups = groupAccounts(accounts);
  const selectedAccount = accounts.find((account) => account.id === requestedAccountId) ?? accountGroups[0]?.accounts[0] ?? null;

  useEffect(() => {
    if (selectedBudget?.id) dispatch(fetchAllAccounts());
  }, [dispatch, selectedBudget?.id]);

  // So the next visit can ask for its transactions before the accounts are known.
  const budgetId = selectedBudget?.id;
  const selectedAccountId = selectedAccount?.id;
  useEffect(() => {
    if (budgetId && selectedAccountId && !requestedAccountId) saveOpeningAccount(budgetId, selectedAccountId);
  }, [budgetId, selectedAccountId, requestedAccountId]);

  return (
    <section className={styles.page}>
      <header className={styles.top}>
        <h1>Accounts</h1>
        <div className={styles.topActions}>
          {accounts.length > 0 && <AccountStats accounts={accounts} />}
          {canEdit && <Button variant="primary" onClick={() => setShowNewAccount(true)}>
            <Plus size={14} weight="bold" />
            New account
          </Button>}
        </div>
      </header>

      {loading === LoadingState.ERROR && accounts.length === 0 ? (
        <div className={styles.message} role="alert">
          <p>{error ?? 'Could not load accounts.'}</p>
          <button type="button" onClick={() => dispatch(fetchAllAccounts())}>Retry</button>
        </div>
      ) : accounts.length === 0 ? (
        <div className={styles.message}>{loading === LoadingState.PENDING || loading === LoadingState.IDLE ? 'Loading accounts…' : 'No accounts in this budget yet. Use New account to add one.'}</div>
      ) : (
        <div className={styles.layout}>
          <AccountList
            groups={accountGroups}
            selectedId={selectedAccountId}
            expanded={expandedGroups}
            onToggle={(type, expanded) => setExpandedGroups((previous) => ({ ...previous, [type]: expanded }))}
            onSelect={(account) => setSearchParams({ account })}
          />
          {selectedAccount && selectedAccountId && (
            <AccountDetail
              account={{ ...selectedAccount, id: selectedAccountId }}
              budgetId={budgetId}
              showStatements={showStatements}
              onShowStatements={(show) =>
                setSearchParams({ account: selectedAccountId, ...(show ? { view: 'statements' } : {}) })
              }
              onEdit={() => setEditingAccount(selectedAccount)}
              onValuesSaved={() => dispatch(fetchAllAccounts())}
            />
          )}
        </div>
      )}

      {canEdit && showNewAccount && (
        <AccountFormModal
          isOpen
          onClose={() => setShowNewAccount(false)}
          onSaved={(account) => account.id && setSearchParams({ account: account.id })}
        />
      )}
      {canEdit && editingAccount && (
        <AccountFormModal key={editingAccount.id} isOpen account={editingAccount} onClose={() => setEditingAccount(null)} />
      )}
    </section>
  );
}
