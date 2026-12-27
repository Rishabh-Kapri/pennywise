import { EditOnly } from '../../sharing/EditOnly';
import { useLoanLinks } from '../useLoanLinks';
import { LinkedLoans } from './LinkedLoans';
import { LoanReviews } from './LoanReviews';
import { Stat, StatRow } from '@/features/reports/components/ReportParts';
import { SettleLoan, SettlementDetails } from './Settlement';
import { Prepayments } from './Prepayments';
import { LoanBalanceChecks, LoanTerms } from './LoanTerms';
import { useState, useEffect, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { BankIcon as Landmark, PencilIcon, PlusIcon } from '@phosphor-icons/react';
import { useAppSelector, useAppDispatch } from '@/app/hooks';
import { fetchAllAccounts, selectLoanAccounts, selectSettledLoans } from '@/features/accounts/store/accountSlice';
import { selectAllLoanMetadata } from '../store/loanSlice';
import { fetchAllTransaction } from '@/features/transactions/store/transactionSlice';
import type { Transaction } from '@/features/transactions/types/transaction.types';
import { apiClient } from '@/utils';
import { calculateAmortizationSchedule, calculateTotalInterest, formatPayoffDuration } from '../utils/payoffCalculator';
import { useLoanHistory } from '../hooks/useLoanHistory';
import LoanPaymentSplit from './LoanPaymentSplit';
import PayoffSimulator from './PayoffSimulator';
import LoanAccountForm from './LoanAccountForm';
import { Button } from '@/components/common';
import styles from './LoanOverview.module.css';
import { formatCurrency } from '@/utils/format';

export default function LoanOverview() {
  const [adding, setAdding] = useState(false);
  const [, setSearchParams] = useSearchParams();
  // The form sits outside the content, which changes while a loan is being created.
  return (
    <>
      <LoanOverviewContent onAdd={() => setAdding(true)} />
      <EditOnly><LoanAccountForm
        isOpen={adding}
        onClose={() => setAdding(false)}
        onCreated={(account) =>
          account.id && setSearchParams({ section: 'loans', account: account.id }, { replace: true })
        }
      /></EditOnly>
    </>
  );
}

/** Hidden until asked for, so it doesn't show in a screenshot or over a shoulder. */
function LoanNumber({ number }: { number: string }) {
  const [shown, setShown] = useState(false);
  return (
    <p className={styles.number}>
      Loan account {shown ? number : `•••• ${number.slice(-4)}`}
      <Button variant="link" size="sm" onClick={() => setShown(!shown)}>
        {shown ? 'Hide' : 'Show'}
      </Button>
    </p>
  );
}

function LoanOverviewContent({ onAdd }: { onAdd: () => void }) {
  // rendered as a Settings section, so the selected loan rides on ?account=
  const [searchParams, setSearchParams] = useSearchParams();
  const id = searchParams.get('account') ?? undefined;
  const dispatch = useAppDispatch();
  const openLoans = useAppSelector(selectLoanAccounts);
  const settledLoans = useAppSelector(selectSettledLoans);
  const loanAccounts = useMemo(() => [...openLoans, ...settledLoans], [openLoans, settledLoans]);
  const allMetadata = useAppSelector(selectAllLoanMetadata);
  const { transactions: rows } = useAppSelector((state) => state.transactions);

  const [activeTab, setActiveTab] = useState<'overview' | 'activity'>('overview');
  const [showSimulator, setShowSimulator] = useState(false);
  const [showEditForm, setShowEditForm] = useState(false);

  // Find the selected loan account
  const selectedAccount = useMemo(
    () => loanAccounts.find((acc) => acc.id === id) ?? loanAccounts[0] ?? null,
    [loanAccounts, id],
  );

  const transactions = useMemo(
    () => rows.filter((row) => row.accountId === selectedAccount?.id),
    [rows, selectedAccount?.id],
  );
  const links = useLoanLinks(selectedAccount?.id ?? '', loanAccounts, allMetadata);
  const original = selectedAccount?.id ? (allMetadata[selectedAccount.id] ?? null) : null;
  // refetch when a payment lands (balance) or the terms are edited
  const terms = links.current;
  const loanMeta = useMemo(
    () =>
      original && terms
        ? { ...original, interestRate: terms.rate, monthlyPayment: terms.amount }
        : original,
    [original, terms],
  );
  const { history, error: historyError } = useLoanHistory(
    selectedAccount?.id,
    `${links.revision}:${selectedAccount?.balance ?? 0}:${JSON.stringify(loanMeta)}:${links.prepaidKey}`,
  );

  // Fetch transactions when switching to activity tab or when account changes
  useEffect(() => {
    if (activeTab === 'activity' && selectedAccount?.id) {
      dispatch(fetchAllTransaction({ accountIds: [selectedAccount.id] }));
    }
  }, [activeTab, selectedAccount?.id, dispatch]);

  // Build category lookup from paired transfer transactions
  const [categoryMap, setCategoryMap] = useState<Record<string, string>>({});
  useEffect(() => {
    if (activeTab !== 'activity' || transactions.length === 0) return;

    const idsNeedingCategory = transactions
      .filter((t) => !t.categoryName && t.transferTransactionId)
      .map((t) => t.transferTransactionId!);

    if (idsNeedingCategory.length === 0) return;

    // Fetch all transactions to find the paired ones with categories
    apiClient
      .get<Transaction[]>('transactions/normalized')
      .then((allTxns) => {
        const map: Record<string, string> = {};
        for (const txn of allTxns) {
          if (txn.id && idsNeedingCategory.includes(txn.id) && txn.categoryName) {
            map[txn.id] = txn.categoryName;
          }
        }
        setCategoryMap(map);
      })
      .catch(() => {
        /* silent */
      });
  }, [activeTab, transactions]);

  // Computed payoff data. The balance comes from the API's amortized history,
  // where each recorded payment first clears accrued interest; only the rest
  // reduces principal. Until it loads (or if it fails), fall back to treating
  // every payment as principal, which overstates progress.
  const payoffData = useMemo(() => {
    if (!loanMeta || !selectedAccount) return null;

    const totalPayments = Math.abs(selectedAccount.balance ?? 0);
    const currentBalance = history ? history.balance : Math.max(loanMeta.originalBalance - totalPayments, 0);
    const principalPaid = history ? history.principalPaid : totalPayments;
    const interestPaid = history ? history.interestPaid : 0;
    const baseInput = {
      currentBalance,
      interestRate: loanMeta.interestRate,
      monthlyPayment: loanMeta.monthlyPayment,
    };

    const schedule = calculateAmortizationSchedule(baseInput);
    const remainingInterest = calculateTotalInterest(baseInput);
    const payoffMonths = schedule.length;
    const percentPaid =
      loanMeta.originalBalance > 0 ? Math.min(Math.round((principalPaid / loanMeta.originalBalance) * 100), 100) : 0;

    // what the next payment does: interest on what's left, the rest to principal
    const nextInterest = schedule[0]?.interestPayment ?? 0;

    // Projected payoff date
    const payoffDate = new Date();
    payoffDate.setMonth(payoffDate.getMonth() + payoffMonths);

    return {
      currentBalance,
      principalPaid,
      interestPaid,
      remainingInterest,
      lifetimeInterest: interestPaid + remainingInterest,
      payoffMonths,
      percentPaid,
      nextInterest,
      payoffDate,
      exact: history !== null,
    };
  }, [selectedAccount, loanMeta, history]);

  const selectAccount = (accountId: string) => {
    setSearchParams({ section: 'loans', account: accountId }, { replace: true });
  };

  // Empty state — no loan accounts
  if (loanAccounts.length === 0) {
    return (
      <div className={styles.container}>
        <div className={styles.emptyState}>
          <Landmark size={48} />
          <h2>No loans yet</h2>
          <p>
            Add a loan to see what is left, how each payment is split and when it ends.
          </p>
          <EditOnly><Button variant="primary" onClick={onAdd}>
            <PlusIcon size={16} /> Add a loan
          </Button></EditOnly>
        </div>
      </div>
    );
  }

  // The sidebar deep-links here, but the section has to stand on its own when
  // opened from Settings.
  const pills = (accounts: typeof loanAccounts) => (
    <div className={styles.accountSwitcher}>
      {accounts.map((account) => (
        <button
          key={account.id}
          type="button"
          className={account.id === selectedAccount?.id ? styles.accountPillActive : styles.accountPill}
          onClick={() => account.id && selectAccount(account.id)}
        >
          {account.name}
        </button>
      ))}
    </div>
  );
  const switcher = (
    <>
      <div className={styles.switcherRow}>
        {loanAccounts.length > 1 && openLoans.length > 0 && pills(openLoans)}
        <EditOnly><Button variant="secondary" size="sm" onClick={onAdd}>
          <PlusIcon size={16} /> Add a loan
        </Button></EditOnly>
      </div>
      {settledLoans.length > 0 && (
        <details className={styles.settled} open={selectedAccount?.closed || undefined}>
          <summary>Settled · {settledLoans.length}</summary>
          {pills(settledLoans)}
        </details>
      )}
    </>
  );

  // No metadata for this account
  if (!loanMeta || !payoffData || !selectedAccount) {
    return (
      <div className={styles.container}>
        {switcher}
        <div className={styles.emptyState}>
          <h2>Loan details missing</h2>
          <p>
            This loan account doesn&apos;t have interest rate or payment information yet. Please re-create it with the
            loan form.
          </p>
        </div>
      </div>
    );
  }

  const settled = selectedAccount.closed;
  const refreshLoans = () => void dispatch(fetchAllAccounts());

  return (
    <div className={styles.container}>
      {switcher}

      {/* Header */}
      <div className={styles.header}>
        <div>
          <h2>{selectedAccount.name}</h2>
          {original?.accountNumber && <LoanNumber key={selectedAccount.id} number={original.accountNumber} />}
        </div>
        {!settled && (
        <div className={styles.headerRight}>
          <EditOnly><Button variant="secondary" size="sm" className={styles.growOnPhone} onClick={() => setShowEditForm(true)}>
            <PencilIcon size={16} /> Edit
          </Button></EditOnly>
          <Button variant="primary" className={styles.growOnPhone} onClick={() => setShowSimulator(true)}>
            Try paying more
          </Button>
        </div>
        )}
      </div>

      {/* Tabs */}
      <div className={styles.tabs}>
        <button
          className={activeTab === 'overview' ? styles.tabActive : styles.tab}
          onClick={() => setActiveTab('overview')}
        >
          Overview
        </button>
        <button
          className={activeTab === 'activity' ? styles.tabActive : styles.tab}
          onClick={() => setActiveTab('activity')}
        >
          Activity
        </button>
      </div>

      {activeTab === 'overview' && (
        <>
          {!settled && <EditOnly><LoanReviews key={`reviews-${selectedAccount.id}`} links={links} /></EditOnly>}
          <StatRow>
            <Stat
              label="Left to repay"
              value={payoffData.currentBalance}
              detail={`${payoffData.percentPaid}% of ${formatCurrency(loanMeta.originalBalance)} repaid`}
            />
            <Stat
              label="Paid so far"
              value={payoffData.principalPaid + payoffData.interestPaid}
              detail={`${formatCurrency(payoffData.principalPaid)} principal, ${formatCurrency(payoffData.interestPaid)} interest`}
            />
            {!settled && (
              <>
                <Stat
                  label="Interest still to pay"
                  value={payoffData.remainingInterest}
                  detail={`${formatCurrency(payoffData.lifetimeInterest)} over the whole loan`}
                />
                <Stat
                  label="EMI"
                  value={loanMeta.monthlyPayment}
                  detail={`${loanMeta.interestRate}% a year, ${formatCurrency(payoffData.nextInterest)} of the next one is interest`}
                />
              </>
            )}
          </StatRow>
          <div className={styles.progress}>
            <div
              className={styles.track}
              role="progressbar"
              aria-label="Principal repaid"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={payoffData.percentPaid}
            >
              <i style={{ width: `${payoffData.percentPaid}%` }} />
            </div>
            <p className={styles.muted}>
              {!payoffData.exact
                ? historyError
                  ? "Couldn't load the payment history, so every payment is counted as principal for now."
                  : 'Loading the payment history…'
                : settled
                  ? 'This loan is settled.'
                  : `At this EMI the loan ends in ${payoffData.payoffDate.toLocaleDateString('en-IN', { month: 'long', year: 'numeric' })}, ${formatPayoffDuration(payoffData.payoffMonths)} from now.`}
            </p>
          </div>
          {history && history.months.some((m) => m.payment > 0) && <LoanPaymentSplit months={history.months} />}
          {settled ? (
            <SettlementDetails key={selectedAccount.id} links={links} onReopened={refreshLoans} />
          ) : (
            <>
              <LinkedLoans key={`links-${selectedAccount.id}`} links={links} />
              <div className={styles.columns}>
                <div className={styles.column}>
                  <LoanTerms
                    key={`terms-${selectedAccount.id}`}
                    links={links}
                    onEditStart={() => setShowEditForm(true)}
                  />
                  <Prepayments key={`prepaid-${selectedAccount.id}`} links={links} />
                </div>
                <div className={styles.column}>
                  <LoanBalanceChecks key={`checks-${selectedAccount.id}`} links={links} />
                  <SettleLoan key={`settle-${selectedAccount.id}`} links={links} onSettled={refreshLoans} />
                </div>
              </div>
            </>
          )}
        </>
      )}

      {activeTab === 'activity' && (
        <div className={styles.activitySection}>
          {transactions.length === 0 ? (
            <div className={styles.emptyState}>
              <p>No transactions recorded for this loan account yet.</p>
            </div>
          ) : (
            <table className={styles.txnTable}>
              <thead>
                <tr>
                  <th>Date</th>
                  <th>Payee</th>
                  <th>Category</th>
                  <th className={styles.txnAmountCol}>Amount</th>
                </tr>
              </thead>
              <tbody>
                {transactions.map((txn: Transaction) => (
                  <tr key={txn.id}>
                    <td>
                      {new Date(txn.date).toLocaleDateString('en-IN', {
                        day: 'numeric',
                        month: 'short',
                        year: 'numeric',
                      })}
                    </td>
                    <td>{txn.payeeName || '—'}</td>
                    <td>{txn.categoryName || categoryMap[txn.transferTransactionId ?? ''] || '—'}</td>
                    <td
                      className={`${styles.txnAmountCol} ${(txn.inflow ?? 0) > 0 ? styles.balancePositive : styles.balanceNegative}`}
                    >
                      {formatCurrency(txn.inflow ?? txn.outflow ?? 0)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      )}

      {/* Payoff Simulator Modal */}
      {showSimulator && (
        <PayoffSimulator
          isOpen
          onClose={() => setShowSimulator(false)}
          currentBalance={payoffData.currentBalance}
          interestRate={loanMeta.interestRate}
          minimumPayment={loanMeta.monthlyPayment}
        />
      )}

      {/* Edit Loan Modal */}
      <EditOnly><LoanAccountForm
        isOpen={showEditForm}
        onClose={() => setShowEditForm(false)}
        editData={{
          accountId: selectedAccount.id!,
          accountName: selectedAccount.name,
          metadata: original ?? loanMeta,
        }}
      /></EditOnly>
    </div>
  );
}
