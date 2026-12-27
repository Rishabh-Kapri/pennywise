import { useCanEdit } from '../../sharing/useCanEdit';
import { AssetValues } from '../components/AssetValues';
import { useCallback, useMemo, useState } from 'react';
import { ActivityIndicator, Pressable, RefreshControl, StyleSheet, useWindowDimensions, View } from 'react-native';
import { useNavigation, useRoute, type RouteProp } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { ChevronRight, FileText, HandCoins, Pencil, ReceiptText, SlidersHorizontal } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { EmptyState } from '../../../components/EmptyState';
import { Hatch } from '../../../components/Hatch';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import type { RootStackParamList } from '../../../navigation/types';
import { colors, radii, screenPadding, spacing } from '../../../theme';
import { formatCurrency, formatDayMonthYear, formatRelativeDay } from '../../../utils/date';
import { StatementViewer } from '../../reconcile/components/StatementViewer';
import { statementIsFor, useStatementList } from '../../reconcile/statementApi';
import type { StatementImport, StatementSectionSummary } from '../../reconcile/types';
import { TransactionEditor, createDraft, type TxnDraft } from '../../transactions/components/TransactionEditor';
import { TransactionRow } from '../../transactions/components/TransactionRow';
import { EMPTY_FILTERS, transactionListQuery } from '../../transactions/filters';
import { useTransactionPages } from '../../transactions/hooks/useTransactionPages';
import { fetchAllTransactions, updateTransactionStatus } from '../../transactions/store/transactionSlice';
import { TransactionStatus, type Transaction } from '../../transactions/types';
import { AccountForm } from '../components/AccountForm';
import { BankBadge } from '../components/BankBadge';
import { CardWallet } from '../components/CardWallet';
import { fetchAllAccounts } from '../store/accountSlice';
import { BudgetAccountType, accountTypeName, isLoanType } from '../types';

function longDate(date?: string) {
  return date ? formatDayMonthYear(date) : '';
}

function Fact({ label, value, tone }: { label: string; value: string; tone?: 'danger' }) {
  return (
    <View style={styles.fact}>
      <AppText variant="caption" muted>
        {label}
      </AppText>
      <AppText weight="semibold" tabular tone={tone}>
        {value}
      </AppText>
    </View>
  );
}

/**
 * One account: its balance (a card drawn in its holder), the latest statement
 * of a card, and its transactions. Edit opens the account form.
 */
export function AccountScreen() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { id } = useRoute<RouteProp<RootStackParamList, 'Account'>>().params;
  const account = useAppSelector((state) => state.accounts.allAccounts.find((item) => item.id === id));
  const tags = useAppSelector((state) => state.tags.tags);
  const { width } = useWindowDimensions();
  const [editing, setEditing] = useState(false);
  const [hidden, setHidden] = useState(false);
  const [draft, setDraft] = useState<TxnDraft | null>(null);
  const [editorKey, setEditorKey] = useState(0);

  const isCard = account?.type === BudgetAccountType.CREDIT_CARD;
  const isLoan = account ? isLoanType(account.type) : false;

  const query = useMemo(() => transactionListQuery({ ...EMPTY_FILTERS, accountIds: [id] }, { limit: 30 }), [id]);
  const pages = useTransactionPages(query);
  const { imports } = useStatementList();

  const statements = useMemo(() => imports.filter((imp) => statementIsFor(imp, id)), [imports, id]);
  // the newest statement read for this card, by the period it covers
  const latestRead = useMemo(() => {
    let best: { section: StatementSectionSummary; statement: StatementImport } | null = null;
    for (const imp of statements) {
      if (imp.status !== 'ready') continue;
      for (const section of imp.summary ?? []) {
        if (section.accountId && section.accountId !== id) continue;
        if (!best || (section.periodEnd ?? '') > (best.section.periodEnd ?? '')) best = { section, statement: imp };
      }
    }
    return best;
  }, [statements, id]);
  const latest = latestRead?.section ?? null;
  const [viewing, setViewing] = useState(false);

  const { reload } = pages;
  const refresh = useCallback(() => {
    dispatch(fetchAllAccounts());
    void reload();
  }, [dispatch, reload]);

  const openTxn = useCallback((txn: Transaction) => {
    setEditorKey((key) => key + 1);
    setDraft(createDraft(txn));
  }, []);
  const approveTxn = useCallback(
    (txn: Transaction) => {
      if (!txn.id) return;
      void dispatch(updateTransactionStatus({ id: txn.id, status: TransactionStatus.APPROVED, version: txn.version }))
        .unwrap()
        .then(() => reload())
        .catch(() => undefined);
    },
    [dispatch, reload]
  );

  if (!account) {
    return (
      <Screen>
        <StackHeader title="Account" />
        <EmptyState icon={<ReceiptText size={26} color={colors.primary} />} title="Account not found" body="It may have been deleted." />
      </Screen>
    );
  }

  const balance = account.value ?? account.balance ?? 0;
  const subtitle = [
    accountTypeName(account.type),
    account.suffix ? `••${account.suffix}` : '',
    account.closed ? 'Closed' : '',
    account.createdAt ? `Added ${longDate(account.createdAt)}` : ''
  ]
    .filter(Boolean)
    .join(' · ');

  // the day groups of the list, as on the Transactions tab
  const days: { date: string; items: Transaction[] }[] = [];
  for (const txn of pages.items) {
    const last = days[days.length - 1];
    if (last && last.date === txn.date) last.items.push(txn);
    else days.push({ date: txn.date, items: [txn] });
  }

  return (
    <Screen refreshControl={<RefreshControl refreshing={false} onRefresh={refresh} tintColor={colors.primary} />}>
      <StackHeader
        title={account.name}
        subtitle={subtitle}
        right={canEdit && (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={`Edit ${account.name}`}
            style={({ pressed }) => [styles.iconButton, pressed && styles.pressed]}
            onPress={() => setEditing(true)}
          >
            <Pencil size={17} color={colors.text} />
          </Pressable>
        )}
      />

      {isCard ? (
        <CardWallet
          name={account.name}
          suffix={account.suffix}
          balance={balance}
          dueDate={latest?.dueDate?.slice(0, 10)}
          hidden={hidden}
          onToggleHidden={() => setHidden((value) => !value)}
          width={width - screenPadding * 2}
        />
      ) : (
        <View style={styles.hero}>
          <Hatch color={colors.onHero} gap={9} opacity={0.05} />
          <BankBadge name={account.name} bank={account.bank} type={account.type} size={44} />
          <View style={styles.heroText}>
            <AppText variant="caption" style={styles.onHeroMuted}>
              {account.value === undefined ? 'Balance' : 'Value'}
            </AppText>
            <AppText
              variant="title"
              tabular
              numberOfLines={1}
              adjustsFontSizeToFit
              style={balance < 0 ? styles.heroNegative : styles.onHero}
            >
              {formatCurrency(balance)}
            </AppText>
          </View>
        </View>
      )}

      {isCard ? (
        <View style={styles.panel}>
          <View style={styles.panelHead}>
            <FileText size={16} color={colors.primary} />
            <AppText weight="semibold" style={styles.grow}>
              {latest ? 'Latest statement' : 'Statements'}
            </AppText>
            {latest?.periodStart && latest.periodEnd ? (
              <AppText variant="caption" muted>
                {`${longDate(latest.periodStart)} – ${longDate(latest.periodEnd)}`}
              </AppText>
            ) : null}
          </View>
          {latest ? (
            <View style={styles.facts}>
              <Fact label="Total due" value={latest.totalDue != null ? formatCurrency(latest.totalDue) : '—'} />
              <Fact label="Due on" value={latest.dueDate ? longDate(latest.dueDate.slice(0, 10)) : '—'} />
              <Fact label="Owed now" value={formatCurrency(Math.max(-balance, 0))} tone={balance < 0 ? 'danger' : undefined} />
            </View>
          ) : (
            <AppText variant="caption" muted>
              Upload this card's statement PDF to check it against your transactions and see the amount due.
            </AppText>
          )}
          <View style={styles.statementActions}>
            {latestRead ? (
              <Button size="sm" style={styles.grow} onPress={() => setViewing(true)}>
                View statement
              </Button>
            ) : null}
            <Button
              variant="secondary"
              size="sm"
              style={styles.grow}
              onPress={() => navigation.navigate('Reconcile', { accountId: id })}
            >
              {statements.length ? `All statements · ${statements.length}` : 'Upload a statement'}
            </Button>
          </View>
        </View>
      ) : null}

      {account.type === 'asset' ? <AssetValues account={account} onSaved={() => dispatch(fetchAllAccounts())} /> : null}

      {isLoan ? (
        <Pressable
          accessibilityRole="button"
          style={({ pressed }) => [styles.linkRow, pressed && styles.pressed]}
          onPress={() => navigation.navigate('Loans')}
        >
          <HandCoins size={18} color={colors.primary} />
          <AppText weight="medium" style={styles.grow}>
            Payoff plan and loan details
          </AppText>
          <ChevronRight size={18} color={colors.faint} />
        </Pressable>
      ) : null}

      <View style={styles.listHead}>
        <AppText variant="heading" style={styles.grow}>
          Transactions
        </AppText>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Filter this account's transactions"
          hitSlop={8}
          style={({ pressed }) => [styles.filterLink, pressed && styles.pressed]}
          onPress={() => navigation.navigate('Main', { screen: 'Transactions', params: { accountId: id } })}
        >
          <SlidersHorizontal size={14} color={colors.primary} />
          <AppText variant="caption" weight="semibold" tone="primary">
            Filter
          </AppText>
        </Pressable>
      </View>

      {pages.isLoading && !pages.items.length ? (
        <ActivityIndicator color={colors.primary} style={styles.loading} />
      ) : pages.error ? (
        <AppText variant="caption" tone="danger">
          {pages.error}
        </AppText>
      ) : days.length ? (
        <View>
          {days.map((day) => (
            <View key={day.date}>
              <View style={styles.dayHeader}>
                <AppText variant="caption" tone="faint">
                  {formatRelativeDay(day.date)}
                </AppText>
                <View style={styles.dayRule} />
              </View>
              {day.items.map((txn) => (
                <TransactionRow key={txn.id} txn={txn} tags={tags} onPress={openTxn} onApprove={approveTxn} />
              ))}
            </View>
          ))}
          {pages.nextCursor ? (
            <Button variant="ghost" disabled={pages.isLoadingMore} onPress={() => void pages.loadMore()}>
              {pages.isLoadingMore ? 'Loading…' : 'Load more'}
            </Button>
          ) : null}
        </View>
      ) : (
        <EmptyState
          icon={<ReceiptText size={26} color={colors.primary} />}
          title="No transactions"
          body="Nothing recorded in this account yet."
        />
      )}

      {canEdit && editing ? <AccountForm account={account} onClose={() => setEditing(false)} onDeleted={() => navigation.goBack()} /> : null}

      {viewing && latestRead ? (
        <StatementViewer
          statement={latestRead.statement}
          title={
            latestRead.section.periodStart && latestRead.section.periodEnd
              ? `${longDate(latestRead.section.periodStart)} – ${longDate(latestRead.section.periodEnd)}`
              : 'Statement'
          }
          onClose={() => setViewing(false)}
        />
      ) : null}

      {draft ? (
        <TransactionEditor
          key={editorKey}
          initialDraft={draft}
          onClose={() => setDraft(null)}
          onSaved={() => {
            setDraft(null);
            refresh();
            dispatch(fetchAllTransactions());
          }}
        />
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  iconButton: {
    width: 38,
    height: 38,
    borderRadius: 19,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surface
  },
  pressed: {
    opacity: 0.75
  },
  grow: {
    flex: 1,
    minWidth: 0
  },
  hero: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    borderRadius: radii.lg,
    backgroundColor: colors.hero,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.heroBorder,
    padding: spacing.lg,
    overflow: 'hidden'
  },
  heroText: {
    flex: 1,
    minWidth: 0,
    gap: 2
  },
  onHero: {
    color: colors.onHero
  },
  onHeroMuted: {
    color: colors.onHeroMuted
  },
  heroNegative: {
    color: colors.heroNegative
  },
  panel: {
    gap: spacing.md,
    borderRadius: radii.lg,
    backgroundColor: colors.surface,
    padding: spacing.md
  },
  panelHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  },
  facts: {
    flexDirection: 'row',
    gap: spacing.sm
  },
  statementActions: {
    flexDirection: 'row',
    gap: spacing.sm
  },
  fact: {
    flex: 1,
    minWidth: 0,
    gap: 2,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm
  },
  linkRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    borderRadius: radii.lg,
    backgroundColor: colors.surface,
    paddingHorizontal: spacing.md,
    minHeight: 52
  },
  listHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    marginTop: spacing.xs
  },
  filterLink: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4
  },
  loading: {
    paddingVertical: spacing.xl
  },
  dayHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingHorizontal: spacing.xs,
    paddingTop: spacing.sm,
    paddingBottom: spacing.sm
  },
  dayRule: {
    flex: 1,
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.borderLight
  }
});
