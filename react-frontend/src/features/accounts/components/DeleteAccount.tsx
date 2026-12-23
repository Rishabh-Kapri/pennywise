import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button } from '@/components/common';
import { Modal } from '@/components/common/Modal/Modal';
import { selectSelectedMonth } from '@/features/budget/store/budgetSlice';
import { fetchAllCategoryGroups, fetchInflowAmount } from '@/features/category/store/categorySlice';
import { fetchAllLoanMetadata } from '@/features/loans/store/loanSlice';
import { fetchAllPayees } from '@/features/payees/store/payeeSlice';
import { apiClient, errorMessage, toast } from '@/utils';
import { formatDate } from '@/utils/date.utils';
import { formatBudgetAmount } from '@/utils/format';
import { fetchAllAccounts } from '../store/accountSlice';
import type { Account } from '../types/account.types';
import styles from './DeleteAccount.module.css';

interface Use {
  kind: string;
  count: number;
  items: { id: string; label: string; date?: string; amount?: number }[];
}
interface Usage {
  canDelete: boolean;
  inUse: Use[];
  removes: { openingBalance: number; loanDetails: boolean; statementPassword: boolean; payeeRules: number; assetValues: number };
}

const day = (date: string) =>
  formatDate(new Date(`${date}T00:00:00`), { day: 'numeric', month: 'short', year: 'numeric' }, 'en-IN');

/** Each kind of use: its name, what to do about it, and where. */
function describe(kind: string, accountId: string) {
  switch (kind) {
    case 'transactions':
      return { title: 'Transactions', hint: 'Delete them or move them to another account.', to: `/accounts?account=${accountId}` };
    case 'transfers':
      return { title: 'Transfers from other accounts', hint: 'Delete them or choose another payee.', to: '/transactions' };
    case 'recurring':
      return { title: 'Recurring transactions', hint: 'Delete them, even if they are paused.', to: '/settings?section=recurring' };
    case 'statements':
      return { title: 'Statements', hint: 'Delete them, or match them to another account.', to: '/settings?section=reconcile' };
    case 'linkedLoans':
      return { title: 'Linked loans', hint: 'They share an EMI with this loan, or did.', to: `/settings?section=loans&account=${accountId}` };
    case 'goals':
      return { title: 'Goals', hint: 'Delete them, or choose another loan to pay off.', to: '/plan?tab=goals' };
    default:
      return { title: kind, hint: '', to: '/accounts' };
  }
}

/** Shows what uses an account, and deletes it once nothing does. */
export function DeleteAccount({ account, onBack, onClose }: { account: Account; onBack: () => void; onClose: () => void }) {
  const dispatch = useAppDispatch();
  const month = useAppSelector(selectSelectedMonth);
  const [usage, setUsage] = useState<Usage | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [deleting, setDeleting] = useState(false);
  const id = account.id!;

  const load = useCallback(() => apiClient.get<Usage>(`accounts/${id}/usage`), [id]);
  useEffect(() => {
    let live = true;
    load()
      .then((found) => live && setUsage(found))
      .catch((err) => live && setError(errorMessage(err, 'Could not check what uses this account.')));
    return () => {
      live = false;
    };
  }, [load]);

  const remove = async () => {
    setDeleting(true);
    setError(null);
    try {
      await apiClient.delete(`accounts/${id}`);
    } catch (err) {
      setError(errorMessage(err, 'Could not delete the account.'));
      // Something may have started using it since; show what.
      await load().then(setUsage).catch(() => undefined);
      setDeleting(false);
      return;
    }
    toast.success(`${account.name} deleted`);
    onClose();
    dispatch(fetchAllAccounts());
    dispatch(fetchAllPayees());
    dispatch(fetchAllLoanMetadata());
    dispatch(fetchInflowAmount());
    if (month) dispatch(fetchAllCategoryGroups(month));
  };

  const removes = usage?.removes;
  const removed = removes
    ? [
        removes.openingBalance !== 0 &&
          `Its opening balance. Ready to Assign changes by ${removes.openingBalance < 0 ? '+' : ''}${formatBudgetAmount(-removes.openingBalance)}.`,
        removes.loanDetails && 'Its loan details, rate and EMI history. Its budget category stays.',
        removes.assetValues > 0 && 'Its recorded values, which leave net worth and its history.',
        removes.statementPassword && 'Its saved statement password.',
        removes.payeeRules > 0 &&
          `${removes.payeeRules} payee ${removes.payeeRules === 1 ? 'rule' : 'rules'} that file transactions as a transfer to it.`,
      ].filter((line): line is string => Boolean(line))
    : [];

  return (
    <Modal isOpen onClose={() => !deleting && onClose()}>
      <div className={styles.body}>
        <h2>Delete {account.name}?</h2>
        {!usage && !error && <p role="status">Checking what uses this account…</p>}
        {usage && !usage.canDelete && (
          <>
            <p>
              This account can’t be deleted while it’s in use. Clear the items below first
              {account.closed ? '.' : ', or close the account to hide it and keep its history.'}
            </p>
            {usage.inUse.map((use) => {
              const { title, hint, to } = describe(use.kind, id);
              return (
                <section key={use.kind} className={styles.group} aria-label={title}>
                  <header>
                    <h3>
                      {title} <span>{use.count}</span>
                    </h3>
                    <Link to={to} onClick={onClose}>
                      View
                    </Link>
                  </header>
                  {hint && <small>{hint}</small>}
                  <ul>
                    {use.items.map((item) => (
                      <li key={item.id}>
                        <span className={styles.label}>{item.label}</span>
                        {item.date && <span className={styles.date}>{day(item.date)}</span>}
                        {item.amount !== undefined && <span className={styles.amount}>{formatBudgetAmount(item.amount)}</span>}
                      </li>
                    ))}
                    {use.count > use.items.length && <li className={styles.date}>and {use.count - use.items.length} more</li>}
                  </ul>
                </section>
              );
            })}
          </>
        )}
        {usage?.canDelete && (
          <>
            <p>Nothing uses this account. Deleting it can’t be undone.</p>
            {removed.length > 0 && (
              <section className={styles.group} aria-label="Also removed">
                <h3>Also removed</h3>
                <ul>
                  {removed.map((line) => (
                    <li key={line}>{line}</li>
                  ))}
                </ul>
              </section>
            )}
          </>
        )}
        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}
        <div className={styles.actions}>
          <Button variant="secondary" onClick={onBack} disabled={deleting}>
            Back
          </Button>
          <Button variant="danger" onClick={() => void remove()} disabled={!usage?.canDelete || deleting}>
            {deleting ? 'Deleting…' : 'Delete account'}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
