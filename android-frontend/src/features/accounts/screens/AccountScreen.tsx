import { useCanEdit } from '../../sharing/useCanEdit';
import { layout } from '../../../components/layout';
import { AssetValues } from '../components/AssetValues';
import { useCallback, useMemo, useState } from 'react';
import { ActivityIndicator, Pressable, RefreshControl, StyleSheet, useWindowDimensions, View } from 'react-native';
import { useNavigation, useRoute, type RouteProp } from '@react-navigation/native';
import { ChevronRight, HandCoins, Pencil, ReceiptText, SlidersHorizontal } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { EmptyState } from '../../../components/EmptyState';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import { formatDayMonthYear } from '../../../utils/date';
import type { RootNavigation, RootStackParamList } from '../../../navigation/types';
import { colors, radii, screenPadding, spacing } from '../../../theme';
import { StatementViewer } from '../../reconcile/components/StatementViewer';
import { useTransactionEditor } from '../../transactions/hooks/useTransactionEditor';
import { useApproveTransaction } from '../../transactions/hooks/useApproveTransaction';
import { groupByDay } from '../../transactions/dayGroups';
import { DayHeader } from '../../transactions/components/DayHeader';
import { useLatestStatement } from '../hooks/useLatestStatement';
import { createDraft } from '../../transactions/transactionDraft';
import { TransactionRow } from '../../transactions/components/TransactionRow';
import { EMPTY_FILTERS, transactionListQuery } from '../../transactions/filters';
import { useTransactionPages } from '../../transactions/hooks/useTransactionPages';
import { fetchAllTransactions } from '../../transactions/store/transactionSlice';
import type { Transaction } from '../../transactions/types';
import { AccountForm } from '../components/AccountForm';
import { CardWallet } from '../components/CardWallet';
import { fetchAllAccounts } from '../store/accountSlice';
import { BudgetAccountType, accountTypeName, isLoanType } from '../types';
import { StatementPanel } from '../components/StatementPanel';
import { BalanceHero } from '../components/BalanceHero';

/**
 * One account: its balance (a card drawn in its holder), the latest statement
 * of a card, and its transactions. Edit opens the account form.
 */
export function AccountScreen() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const navigation = useNavigation<RootNavigation>();
  const { id } = useRoute<RouteProp<RootStackParamList, 'Account'>>().params;
  const account = useAppSelector((state) => state.accounts.allAccounts.find((item) => item.id === id));
  const tags = useAppSelector((state) => state.tags.tags);
  const { width } = useWindowDimensions();
  const [editing, setEditing] = useState(false);
  const [hidden, setHidden] = useState(false);

  const isCard = account?.type === BudgetAccountType.CREDIT_CARD;
  const isLoan = account ? isLoanType(account.type) : false;

  const query = useMemo(() => transactionListQuery({ ...EMPTY_FILTERS, accountIds: [id] }, { limit: 30 }), [id]);
  const pages = useTransactionPages(query);
  const { count: statementCount, latest: latestRead } = useLatestStatement(id);
  const latest = latestRead?.section ?? null;
  const [viewing, setViewing] = useState(false);

  const { reload } = pages;
  const refresh = useCallback(() => {
    dispatch(fetchAllAccounts());
    void reload();
  }, [dispatch, reload]);

  const { openDraft, editor } = useTransactionEditor(() => {
    refresh();
    dispatch(fetchAllTransactions());
  });
  const openTxn = useCallback((txn: Transaction) => openDraft(createDraft(txn)), [openDraft]);
  const approveTxn = useApproveTransaction(reload);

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
    account.createdAt ? `Added ${formatDayMonthYear(account.createdAt)}` : ''
  ]
    .filter(Boolean)
    .join(' · ');

  const days = groupByDay(pages.items);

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
        <BalanceHero account={account} balance={balance} />
      )}

      {isCard ? (
        <StatementPanel
          latest={latest}
          count={statementCount}
          balance={balance}
          onView={() => setViewing(true)}
          onOpenAll={() => navigation.navigate('Reconcile', { accountId: id })}
        />
      ) : null}

      {account.type === 'asset' ? <AssetValues account={account} onSaved={() => dispatch(fetchAllAccounts())} /> : null}

      {isLoan ? (
        <Pressable
          accessibilityRole="button"
          style={({ pressed }) => [styles.linkRow, pressed && styles.pressed]}
          onPress={() => navigation.navigate('Loans')}
        >
          <HandCoins size={18} color={colors.primary} />
          <AppText weight="medium" style={layout.grow}>
            Payoff plan and loan details
          </AppText>
          <ChevronRight size={18} color={colors.faint} />
        </Pressable>
      ) : null}

      <View style={styles.listHead}>
        <AppText variant="heading" style={layout.grow}>
          Transactions
        </AppText>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Filter this account's transactions"
          hitSlop={8}
          style={({ pressed }) => [layout.rowXs, pressed && styles.pressed]}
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
            <View key={day.title}>
              <DayHeader date={day.title} style={styles.dayHeader} />
              {day.data.map((txn) => (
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
              ? `${formatDayMonthYear(latestRead.section.periodStart)} – ${formatDayMonthYear(latestRead.section.periodEnd)}`
              : 'Statement'
          }
          onClose={() => setViewing(false)}
        />
      ) : null}

      {editor}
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
  loading: {
    paddingVertical: spacing.xl
  },
  dayHeader: {
    paddingTop: spacing.sm
  }
});
