import { layout } from '../../../components/layout';
import { ClosingBalance } from './ClosingBalance';
import { useMemo, useState } from 'react';
import { useAlertedAction } from '../../../utils/useAlertedAction';
import { useMissingDrafts } from '../useMissingDrafts';
import { StyleSheet, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { PickerField, PickerModal, type PickerOption } from '../../../components/Picker';
import { Sheet } from '../../../components/Sheet';
import type { Account } from '../../accounts/types';
import { spacing } from '../../../theme';
import { accountEnding, formatPeriod, signedMoney } from '../statementIdentity';
import {
  signedAmount,
  type StatementCreateItem,
  type StatementDifferenceRequest,
  type StatementRow,
  type StatementSectionReconciliation
} from '../types';
import { errorText } from '../../../utils/errors';
import type { CategoryTarget } from './CategoryButton';
import { SectionTabs, type Tab } from './SectionTabs';
import { CardSummary } from './CardSummary';
import { BalanceCheck } from './BalanceCheck';
import { MissingRows } from './MissingRows';
import { MatchedRows } from './MatchedRows';
import { LedgerOnlyRows } from './LedgerOnlyRows';
import { CoveredRows } from './CoveredRows';
import { LinkCandidates } from './LinkCandidates';

/**
 * One account's block of a statement: what the card says is due, whether the
 * rows add up, and the rows sorted into missing (on the statement, not in
 * Pennywise), matched, and not on the statement. Missing rows can be added as
 * transactions or linked by hand to one that's already there.
 */
export function SectionView({
  statementId,
  section,
  accounts,
  showIdentity,
  categoryName,
  onPickCategory,
  onAccountChange,
  onCreate,
  onLink,
  onUnlink,
  onSetEMI,
  onAddDifference,
  onShowPage
}: {
  statementId: string;
  section: StatementSectionReconciliation;
  accounts: Account[];
  /** name the account and period here: the screen header does when there's one section */
  showIdentity: boolean;
  categoryName: Record<string, string>;
  onPickCategory: (target: CategoryTarget) => void;
  onAccountChange: (accountId: string | null) => Promise<void>;
  onCreate: (items: StatementCreateItem[]) => Promise<void>;
  /** add some of the account's transactions to a row's links */
  onLink: (rowId: string, transactionIds: string[]) => Promise<void>;
  onUnlink: (rowId: string) => Promise<void>;
  /** move a row in or out of Covered by EMI; null goes back to what its text says */
  onSetEMI: (rowId: string, emi: boolean | null) => Promise<void>;
  onAddDifference: (rowId: string, body: StatementDifferenceRequest) => Promise<void>;
  /** set when the statement's PDF is kept: rows can open it at their page */
  onShowPage?: (page: number) => void;
}) {
  const [tab, setTab] = useState<Tab>(section.missing.length > 0 ? 'missing' : 'matched');
  const drafts = useMissingDrafts(section.missing);
  const { busy, run } = useAlertedAction((err) => errorText(err, String(err)));
  const [pickingAccount, setPickingAccount] = useState(false);
  // the row being linked, and what its linked transactions already add up to
  const [linking, setLinking] = useState<{ row: StatementRow; linked: number } | null>(null);

  const accountOptions: PickerOption[] = useMemo(
    () =>
      accounts
        .filter((a) => a.id && !a.closed && !a.deleted)
        .map((a) => ({
          id: a.id as string,
          label: a.name,
          sublabel: a.suffix ? `••${a.suffix}` : undefined
        })),
    [accounts]
  );
  const accountName = accountOptions.find((o) => o.id === section.accountId)?.label ?? section.accountName;

  const ending = accountEnding(section.accountNumber);
  const period = formatPeriod(section.periodStart, section.periodEnd);
  const facts = [
    showIdentity && [section.accountLabel, ending && `ending ${ending}`].filter(Boolean).join(' '),
    showIdentity && period,
    `${section.rowCount} rows`,
    section.currency
  ]
    .filter(Boolean)
    .join(' · ');

  const accountPicker = (
    <PickerModal
      visible={pickingAccount}
      title="Account"
      options={accountOptions}
      selectedId={section.accountId ?? null}
      searchPlaceholder="Search accounts"
      clearLabel={section.accountId ? 'No account' : undefined}
      onSelect={(id) => {
        setPickingAccount(false);
        if ((id ?? null) !== (section.accountId ?? null)) {
          void run(() => onAccountChange(id ?? null), "Couldn't set the account");
        }
      }}
      onClose={() => setPickingAccount(false)}
    />
  );

  if (!section.accountId) {
    return (
      <Card style={styles.state}>
        <AppText variant="heading">Which account is this statement for?</AppText>
        <Caption style={layout.textCenter}>
          {[section.accountLabel, ending && `ending ${ending}`, period].filter(Boolean).join(' · ')}
        </Caption>
        {ending ? (
          <AppText variant="caption" tone="faint" style={layout.textCenter}>
            No account ends in {ending}. Set an account's last digits to {ending} and future statements will be matched to it
            automatically.
          </AppText>
        ) : null}
        <View style={styles.fullWidth}>
          <PickerField label="Account" value={null} placeholder="Choose an account" onPress={() => setPickingAccount(true)} />
        </View>
        {accountPicker}
      </Card>
    );
  }

  return (
    <View style={layout.gapMd}>
      <View style={styles.sectionHead}>
        <Caption style={layout.grow}>{facts}</Caption>
      </View>
      <PickerField label="Account" value={accountName} onPress={() => setPickingAccount(true)} />
      {accountPicker}

      <CardSummary section={section} />
      <ClosingBalance statementId={statementId} section={section} />

      {section.balanceCheck ? <BalanceCheck check={section.balanceCheck} /> : null}

      <SectionTabs section={section} tab={tab} onChange={setTab} />

      {tab === 'missing' ? (
        <MissingRows
          rows={section.missing}
          drafts={drafts}
          busy={busy}
          categoryName={categoryName}
          onPickCategory={onPickCategory}
          onAdd={() =>
            void run(async () => {
              await onCreate(drafts.selected);
              drafts.clear();
            }, "Couldn't add the transactions")
          }
          onLink={(row) => setLinking({ row, linked: 0 })}
          onSetEMI={onSetEMI}
          onShowPage={onShowPage}
        />
      ) : null}
      {tab === 'matched' ? (
        <MatchedRows
          matches={section.matched}
          busy={busy}
          categoryName={categoryName}
          onPickCategory={onPickCategory}
          onLinkMore={(row, linked) => setLinking({ row, linked })}
          onUnlink={(row) => void run(() => onUnlink(row.id), "Couldn't unlink")}
          onSetEMI={onSetEMI}
          onAddDifference={onAddDifference}
          onShowPage={onShowPage}
        />
      ) : null}
      {tab === 'ledgerOnly' ? <LedgerOnlyRows transactions={section.ledgerOnly} accountName={accountName} /> : null}
      {tab === 'covered' ? (
        <CoveredRows
          rows={section.covered}
          busy={busy}
          onNotEMI={(row) => void run(() => onSetEMI(row.id, false), "Couldn't move it")}
          onLink={(row) => setLinking({ row, linked: 0 })}
          onShowPage={onShowPage}
        />
      ) : null}

      <Sheet
        visible={linking !== null}
        title="Link to transactions"
        subtitle={linking ? `${linking.row.description} · ${signedMoney(signedAmount(linking.row))}` : undefined}
        size="tall"
        onClose={() => setLinking(null)}
      >
        {linking ? (
          <LinkCandidates
            row={linking.row}
            linked={linking.linked}
            candidates={section.ledgerOnly}
            onLink={async (ids) => {
              await onLink(linking.row.id, ids);
              setLinking(null);
              setTab('matched');
            }}
          />
        ) : null}
      </Sheet>
    </View>
  );
}

const styles = StyleSheet.create({
  sectionHead: { flexDirection: 'row', alignItems: 'center' },
  state: { alignItems: 'center', gap: spacing.md, padding: spacing.xl },
  fullWidth: { alignSelf: 'stretch' }
});
