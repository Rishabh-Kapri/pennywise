import { useState, type ReactNode } from 'react';
import { Bank, CheckCircle, WarningCircle } from '@phosphor-icons/react';
import type { Account } from '@/features/accounts/types/account.types';
import { useAttempt } from '@/hooks/useAttempt';
import { toast } from '@/utils';
import { formatDecimal } from '@/utils/format';
import { useBusyId } from '../hooks/useBusyId';
import { useMissingRows } from '../hooks/useMissingRows';
import { useOpenRows } from '../hooks/useOpenRows';
import { useStickyTabs } from '../hooks/useStickyTabs';
import { accountEnding, formatPeriod } from '../statementIdentity';
import type {
  StatementBalanceCheck,
  StatementCreateItem,
  StatementCreateResult,
  StatementDifferenceRequest,
  StatementLedgerTxn,
  StatementRowEdit,
  StatementSectionReconciliation,
} from '../types/reconcile.types';
import { AccountPicker } from './AccountPicker';
import { CardSummary } from './CardSummary';
import { ClosingBalance } from './ClosingBalance';
import { CoveredTab } from './CoveredTab';
import { LedgerOnlyTab } from './LedgerOnlyTab';
import { MatchedTab } from './MatchedTab';
import { MissingTab } from './MissingTab';
import parts from './StatementParts.module.css';
import styles from './SectionReconcile.module.css';

type Tab = 'missing' | 'matched' | 'ledgerOnly' | 'covered';

/** What can be done to a statement row, whichever tab it's in. */
export interface RowActions {
  /** pair a row with some of the account's transactions by hand */
  onLink: (rowId: string, transactionIds: string[]) => Promise<void>;
  /** correct a row read wrong, and put back what was read */
  onEditRow: (rowId: string, edit: StatementRowEdit) => Promise<void>;
  onRevertRow: (rowId: string) => Promise<void>;
  /** move a row in or out of Covered by EMI; null goes back to what its text says */
  onSetEMI: (rowId: string, emi: boolean | null) => Promise<void>;
  /** set when the PDF is kept: rows open it at the page they were read from */
  onShowPage?: (page: number) => void;
  onShowLine?: (line: number) => void;
}

interface SectionReconcileProps extends RowActions {
  statementId: string;
  section: StatementSectionReconciliation;
  accounts: Account[];
  onAccountChange: (accountId: string | null) => Promise<void>;
  onCreate: (items: StatementCreateItem[]) => Promise<StatementCreateResult>;
  /** link several rows and transactions together */
  onLinkMany: (rowIds: string[], transactionIds: string[]) => Promise<void>;
  onUnlink: (rowId: string) => Promise<void>;
  /** book what a linked row's transactions are short of it */
  onAddDifference: (rowId: string, body: StatementDifferenceRequest) => Promise<void>;
  /** take a transaction off Not on statement: another month's, or the wrong account's */
  onSetAside: (transactionId: string, aside: boolean) => Promise<void>;
  /** name the account and period in the section's header: the page header
   * already does when the statement has one section */
  showIdentity?: boolean;
}

/** One account's part of a statement, compared with that account's transactions. */
export function SectionReconcile({
  statementId,
  section,
  accounts,
  onAccountChange,
  onCreate,
  onLinkMany,
  onUnlink,
  onAddDifference,
  onSetAside,
  showIdentity = true,
  ...rowActions
}: SectionReconcileProps) {
  const [tab, setTab] = useState<Tab>(section.missing.length > 0 ? 'missing' : 'matched');
  const { anchorRef, barRef, scrollToTabs } = useStickyTabs(!!section.accountId);
  const [savingAccount, attemptAccount] = useAttempt();

  // The tabs' state is held here, so it's still there after a look at another tab.
  const open = useOpenRows();
  const missing = useMissingRows(section.missing, onCreate);
  const [linkingSelected, setLinkingSelected] = useState(false);
  const [unlinking, changeLink] = useBusyId();
  const [moving, moveAside] = useBusyId();
  const [pickingFor, setPickingFor] = useState<string | null>(null);
  const [coveredPicked, setCoveredPicked] = useState<string[]>([]);
  const [linkingCovered, setLinkingCovered] = useState(false);

  // Stay on the tab: going to Matched lost your place in a long Missing list.
  // The row leaves the list, so say it worked.
  const link = async (rowId: string, transactionIds: string[]) => {
    await rowActions.onLink(rowId, transactionIds);
    open.toggleLink(null);
    toast.success(transactionIds.length > 1 ? `Linked to ${transactionIds.length} transactions` : 'Linked');
  };

  const linkMany = async (rowIds: string[], transactionIds: string[]) => {
    await onLinkMany(rowIds, transactionIds);
    setPickingFor(null);
    setLinkingSelected(false);
    setLinkingCovered(false);
    setCoveredPicked([]);
    // stay on this tab: the linked rows leave it, the rest keep what was typed
  };

  const setAside = (t: StatementLedgerTxn, aside: boolean) =>
    moveAside(t.id, aside ? "Couldn't set it aside" : "Couldn't put it back", async () => {
      await onSetAside(t.id, aside);
      if (pickingFor === t.id) setPickingFor(null);
    });

  const ending = accountEnding(section.accountNumber);
  const label = [section.accountLabel, ending && `ending ${ending}`].filter(Boolean).join(' ');
  const size = [`${section.rowCount} rows`, section.currency];
  const identity = [label, formatPeriod(section.periodStart, section.periodEnd), ...size].filter(Boolean).join(' · ');

  const accountSelect = (
    <div className={parts.accountSelect}>
      <AccountPicker
        accounts={accounts}
        value={section.accountId ?? ''}
        disabled={savingAccount}
        noneLabel={section.accountId ? 'No account' : undefined}
        onChange={(id) => void attemptAccount("Couldn't set the account", () => onAccountChange(id || null))}
      />
    </div>
  );

  if (!section.accountId) {
    return (
      <WhichAccount identity={identity} ending={ending}>
        {accountSelect}
      </WhichAccount>
    );
  }

  const tabs: { id: Tab; label: string; count: number }[] = [
    { id: 'missing', label: 'Missing', count: section.missing.length },
    { id: 'matched', label: 'Matched', count: section.matched.length },
    { id: 'ledgerOnly', label: 'Not on statement', count: section.ledgerOnly.length },
    ...(section.covered?.length
      ? [{ id: 'covered' as Tab, label: 'Covered by EMI', count: section.covered.length }]
      : []),
  ];
  const shared = { open, actions: { ...rowActions, onLink: link }, candidates: section.ledgerOnly };

  return (
    <section className={styles.section}>
      <header className={styles.sectionHeader}>
        <p className={parts.muted}>{showIdentity ? identity : size.filter(Boolean).join(' · ')}</p>
        <label className={parts.inlineField}>
          <span>Account</span>
          {accountSelect}
        </label>
      </header>

      <CardSummary section={section} />
      <ClosingBalance statementId={statementId} section={section} />
      {section.balanceCheck && <BalanceCheck check={section.balanceCheck} />}

      <div ref={anchorRef} className={styles.tabsAnchor} aria-hidden />
      <div ref={barRef} className={styles.tabs} role="tablist">
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            className={`${styles.tab} ${tab === t.id ? styles.tabActive : ''}`}
            onClick={() => {
              setTab(t.id);
              scrollToTabs();
            }}
          >
            {t.label}
            <span className={`${parts.count} ${t.id === 'missing' && t.count > 0 ? styles.countAttention : ''}`}>
              {t.count}
            </span>
          </button>
        ))}
      </div>

      {tab === 'missing' && (
        <MissingTab
          rows={section.missing}
          missing={missing}
          linkingSelected={linkingSelected}
          setLinkingSelected={setLinkingSelected}
          onLinkMany={linkMany}
          {...shared}
        />
      )}
      {tab === 'matched' && (
        <MatchedTab
          matched={section.matched}
          unlinking={unlinking}
          onUnlink={(rowId) => void changeLink(rowId, "Couldn't unlink", () => onUnlink(rowId))}
          onAddDifference={onAddDifference}
          {...shared}
        />
      )}
      {tab === 'ledgerOnly' && (
        <LedgerOnlyTab
          section={section}
          pickingFor={pickingFor}
          setPickingFor={setPickingFor}
          moving={moving}
          onSetAside={(t, aside) => void setAside(t, aside)}
          onLinkMany={linkMany}
        />
      )}
      {tab === 'covered' && (
        <CoveredTab
          rows={section.covered ?? []}
          picked={coveredPicked}
          setPicked={setCoveredPicked}
          linkingPicked={linkingCovered}
          setLinkingPicked={setLinkingCovered}
          onLinkMany={linkMany}
          {...shared}
        />
      )}
    </section>
  );
}

function WhichAccount({ identity, ending, children }: { identity: string; ending?: string; children: ReactNode }) {
  return (
    <section className={parts.stateCard}>
      <Bank size={32} className={parts.stateIcon} />
      <h3>Which account is this statement for?</h3>
      <p className={parts.muted}>{identity}</p>
      {ending && (
        <p className={parts.muted}>
          No account ends in {ending}. Set an account's last digits to {ending} and future statements will be matched to
          it automatically.
        </p>
      )}
      {children}
      <p className={parts.muted}>Its rows will be matched against that account's transactions.</p>
    </section>
  );
}

function BalanceCheck({ check }: { check: StatementBalanceCheck }) {
  if (check.ok) {
    return (
      <p className={parts.okBanner}>
        <CheckCircle size={18} weight="fill" />
        <span>The rows add up to the statement's closing balance of {formatDecimal(check.reported)}.</span>
      </p>
    );
  }
  return (
    <p className={parts.warningBanner}>
      <WarningCircle size={18} />
      <span>
        The rows add up to {formatDecimal(check.computed)}, but the statement closes at {formatDecimal(check.reported)}{' '}
        (off by {formatDecimal(Math.abs(check.difference))}). A row may have been missed or misread.
      </span>
    </p>
  );
}
