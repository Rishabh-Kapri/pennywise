import { EditOnly } from '@/features/sharing/EditOnly';
import { useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { BankIcon as Landmark, PencilIcon, PlusIcon } from '@phosphor-icons/react';
import { useAppDispatch } from '@/app/hooks';
import { Button } from '@/components/common';
import { fetchAllAccounts } from '@/features/accounts/store/accountSlice';
import { useLoanActivity } from '../hooks/useLoanActivity';
import { useSelectedLoan } from '../hooks/useSelectedLoan';
import { LinkedLoans } from './LinkedLoans';
import LoanAccountForm from './LoanAccountForm';
import { LoanActivity } from './LoanActivity';
import { LoanNumber } from './LoanNumber';
import LoanPaymentSplit from './LoanPaymentSplit';
import { LoanReviews } from './LoanReviews';
import { LoanSummary } from './LoanSummary';
import { LoanSwitcher } from './LoanSwitcher';
import { LoanBalanceChecks, LoanTerms } from './LoanTerms';
import PayoffSimulator from './PayoffSimulator';
import { Prepayments } from './Prepayments';
import { SettleLoan, SettlementDetails } from './Settlement';
import parts from './LoanParts.module.css';
import styles from './LoanOverview.module.css';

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

function LoanOverviewContent({ onAdd }: { onAdd: () => void }) {
  const dispatch = useAppDispatch();
  const loan = useSelectedLoan();
  const { loanAccounts, selectedAccount, original, loanMeta, links, history, historyError, payoff } = loan;

  const [activeTab, setActiveTab] = useState<'overview' | 'activity'>('overview');
  const [showSimulator, setShowSimulator] = useState(false);
  const [showEditForm, setShowEditForm] = useState(false);
  const activity = useLoanActivity(selectedAccount?.id, activeTab === 'activity');

  // Empty state — no loan accounts
  if (loanAccounts.length === 0) {
    return (
      <div className={styles.container}>
        <div className={parts.emptyState}>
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

  const switcher = (
    <LoanSwitcher
      openLoans={loan.openLoans}
      settledLoans={loan.settledLoans}
      selected={selectedAccount}
      onSelect={loan.select}
      onAdd={onAdd}
    />
  );

  // No metadata for this account
  if (!loanMeta || !payoff || !selectedAccount) {
    return (
      <div className={styles.container}>
        {switcher}
        <div className={parts.emptyState}>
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
          <LoanSummary
            loanMeta={loanMeta}
            payoff={payoff}
            settled={settled}
            historyError={historyError}
          />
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

      {activeTab === 'activity' && <LoanActivity {...activity} />}

      {/* Payoff Simulator Modal */}
      {showSimulator && (
        <PayoffSimulator
          loan={loanMeta}
          balance={payoff.currentBalance}
          onClose={() => setShowSimulator(false)}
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
