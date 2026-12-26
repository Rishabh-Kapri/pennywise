import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  Pressable,
  RefreshControl,
  SectionList,
  StyleSheet,
  TextInput,
  View
} from 'react-native';
import { useNavigation, useRoute, type RouteProp } from '@react-navigation/native';
import { Plus, ReceiptText, ScanLine, Search, SlidersHorizontal, Sparkles, X } from 'lucide-react-native';
import { Hatch } from '../../../components/Hatch';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { Screen } from '../../../components/Screen';
import { AppText } from '../../../components/AppText';
import { EmptyState } from '../../../components/EmptyState';
import { formatCurrency, formatRelativeDay, formatSignedCurrency } from '../../../utils/date';
import { colors, radii, spacing, tabBarClearance } from '../../../theme';
import type { AppTabParamList } from '../../../navigation/types';
import { amountIn } from '../amount';
import type { Transaction } from '../types';
import { TransactionStatus } from '../types';
import { TransactionEditor, createDraft, type TxnDraft } from '../components/TransactionEditor';
import { AddBillSheet } from '../components/AddBillSheet';
import { BillList } from '../components/BillList';
import { TransactionRow } from '../components/TransactionRow';
import { ActiveFilterChips, TransactionFilterSheet } from '../components/TransactionFilterSheet';
import { useBills } from '../hooks/useBills';
import { useTransactionPages } from '../hooks/useTransactionPages';
import {
  EMPTY_FILTERS,
  countActiveFilters,
  hasActiveFilters,
  monthRange,
  transactionListQuery,
  type TransactionFilters
} from '../filters';
import { fetchAllTransactions, updateTransactionStatus } from '../store/transactionSlice';
import { fetchAllAccounts } from '../../accounts/store/accountSlice';
import { fetchAllPayees } from '../../payees/store/payeeSlice';
import { apiClient } from '../../../utils/api';

type Params = NonNullable<AppTabParamList['Transactions']>;

/** The filters a drill-down (a category, payee or account opened from elsewhere) asks for. */
function filtersFromParams(params: Params): TransactionFilters {
  return {
    ...EMPTY_FILTERS,
    accountIds: params.accountId ? [params.accountId] : [],
    categoryIds: params.categoryId ? [params.categoryId] : [],
    payeeIds: params.payeeId ? [params.payeeId] : [],
    ...(params.month ? monthRange(params.month) : {})
  };
}

export function TransactionsScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation();
  const route = useRoute<RouteProp<AppTabParamList, 'Transactions'>>();
  const { transactions, nextCursor, loadingMore, loading, error } = useAppSelector((state) => state.transactions);
  const tags = useAppSelector((state) => state.tags.tags);
  const [search, setSearch] = useState('');
  const [filters, setFilters] = useState<TransactionFilters>(() =>
    route.params ? filtersFromParams(route.params) : EMPTY_FILTERS
  );
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [draft, setDraft] = useState<TxnDraft | null>(null);
  // bumps per open so the editor always mounts fresh (no picker left open)
  const [editorKey, setEditorKey] = useState(0);

  // A drill-down from another screen becomes filters; the params are then
  // cleared, so taking a filter off doesn't bring it back.
  const params = route.params;
  useEffect(() => {
    if (!params || !(params.accountId || params.categoryId || params.payeeId || params.month)) return;
    setFilters(filtersFromParams(params));
    navigation.setParams({
      accountId: undefined,
      categoryId: undefined,
      categoryName: undefined,
      payeeId: undefined,
      payeeName: undefined,
      month: undefined
    } as never);
  }, [params, navigation]);

  // Filters are applied by the API, like the web's; without any the store's list is shown.
  const filtered = hasActiveFilters(filters);
  const query = useMemo(() => (filtered ? transactionListQuery(filters, { limit: 50 }) : null), [filtered, filters]);
  const pages = useTransactionPages(query);
  const source = filtered ? pages.items : transactions;

  const categoryGroups = useAppSelector((state) => state.categories.allCategoryGroups);
  const shown = useMemo(() => {
    const q = search.trim().toLowerCase();
    const matching = new Set(
      q ? categoryGroups.flatMap((g) => g.categories.filter((c) => c.name.toLowerCase().includes(q)).map((c) => c.id)) : undefined
    );
    return source.filter((txn) => {
      if (!q) return true;
      if (txn.categoryParts?.some((part) => matching.has(part.categoryId))) return true;
      return [txn.payeeName, txn.accountName, txn.categoryName ?? '', txn.note ?? ''].some((value) =>
        (value ?? '').toLowerCase().includes(q)
      );
    });
  }, [search, source, categoryGroups]);

  const sections = useMemo(() => {
    const grouped: { title: string; total: number; data: Transaction[] }[] = [];
    for (const txn of shown) {
      const last = grouped[grouped.length - 1];
      const net = txn.transferAccountId ? 0 : amountIn(txn, filters.categoryIds).net;
      if (last && last.title === txn.date) {
        last.data.push(txn);
        last.total += net;
      } else {
        grouped.push({ title: txn.date, total: net, data: [txn] });
      }
    }
    return grouped;
  }, [shown, filters.categoryIds]);

  // every match, summed by the server; null until it answers
  const totals = filtered ? pages.totals : null;
  const net = totals ? totals.inflow - totals.outflow : 0;

  const reviewCount = useMemo(
    () => transactions.filter((txn) => txn.status === TransactionStatus.UNAPPROVED).length,
    [transactions]
  );
  const filterCount = countActiveFilters(filters);

  const { reload } = pages;
  const refreshLists = useCallback(
    () => Promise.all([dispatch(fetchAllTransactions()), filtered ? reload() : undefined]),
    [dispatch, filtered, reload]
  );
  const [pulling, setPulling] = useState(false);
  const onPull = useCallback(() => {
    setPulling(true);
    void refreshLists().finally(() => setPulling(false));
  }, [refreshLists]);

  const openDraft = useCallback((next: TxnDraft) => {
    setEditorKey((key) => key + 1);
    setDraft(next);
  }, []);
  const openTxn = useCallback((txn: Transaction) => openDraft(createDraft(txn)), [openDraft]);
  const approveTxn = useCallback(
    (txn: Transaction) => {
      if (!txn.id) return;
      void dispatch(updateTransactionStatus({ id: txn.id, status: TransactionStatus.APPROVED, version: txn.version }))
        .unwrap()
        .then(() => {
          // the filtered list is the screen's own copy
          if (filtered) void reload();
        })
        .catch(() => undefined);
    },
    [dispatch, filtered, reload]
  );

  const [addingBill, setAddingBill] = useState(false);
  // counts the widget's asks to scan, so another tap scans again in an open sheet; 0 leaves it to the user
  const [scanRequest, setScanRequest] = useState(0);
  const open = params?.open;
  useEffect(() => {
    if (!open) return;
    navigation.setParams({ open: undefined } as never);
    if (draft) return; // never replace a transaction being typed
    if (open === 'add') {
      if (!addingBill) openDraft(createDraft());
      return;
    }
    setScanRequest((n) => n + 1);
    setAddingBill(true);
  }, [open, draft, addingBill, navigation, openDraft]);
  const closeBill = () => {
    setAddingBill(false);
    setScanRequest(0);
  };
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const bills = useBills(budgetId, () => {
    void refreshLists();
    void dispatch(fetchAllAccounts());
    void dispatch(fetchAllPayees());
  });
  const openTransaction = async (id: string) => {
    try {
      const { data } = await apiClient.get<{ data: Transaction[] }>(`transactions/normalized?id=${id}&limit=1`);
      if (!data?.[0]) throw new Error('It may have been deleted.');
      openTxn(data[0]);
    } catch (err) {
      Alert.alert("Couldn't open that transaction", err instanceof Error ? err.message : 'Please try again.');
    }
  };

  const quickChips = [
    { id: 'all', label: 'All', active: !filters.pendingOnly },
    { id: 'review', label: 'Needs review', active: filters.pendingOnly }
  ] as const;
  const onQuickChip = (id: (typeof quickChips)[number]['id']) =>
    setFilters((current) => ({ ...current, pendingOnly: id === 'review' ? !current.pendingOnly : false }));

  // 'idle' is the moment before the first load starts
  const isListLoading = filtered ? pages.isLoading : loading === 'pending' || loading === 'idle';
  const loadError = filtered ? pages.error : loading === 'error' ? error : null;

  return (
    <Screen scroll={false} style={styles.screen}>
      <View style={styles.header}>
        <AppText variant="title">Transactions</AppText>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Scan or upload a bill"
          style={({ pressed }) => [styles.scanButton, pressed && styles.pressed]}
          onPress={() => setAddingBill(true)}
        >
          <ScanLine size={18} color={colors.text} />
          <AppText variant="caption" weight="semibold">
            Bill
          </AppText>
        </Pressable>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Add transaction"
          style={({ pressed }) => [styles.addButton, pressed && styles.pressed]}
          onPress={() => openDraft(createDraft())}
        >
          <Plus size={18} color={colors.onHero} />
          <AppText variant="caption" weight="semibold" style={styles.onHero}>
            Add
          </AppText>
        </Pressable>
      </View>

      {filtered ? (
        <View style={styles.scopeCard}>
          <Hatch color={colors.onHero} gap={9} opacity={0.05} />
          <View style={styles.scopeText}>
            <AppText variant="caption" style={styles.onHeroMuted} numberOfLines={1}>
              Filtered total
            </AppText>
            <AppText
              variant="title"
              tabular
              style={net < 0 ? styles.heroNegative : styles.onHero}
              numberOfLines={1}
              adjustsFontSizeToFit
            >
              {totals ? formatCurrency(net) : '…'}
            </AppText>
            {totals ? (
              <>
                <View style={styles.totalsRow}>
                  <AppText variant="caption" tabular style={styles.heroPositive}>
                    {`In +${formatCurrency(totals.inflow)}`}
                  </AppText>
                  <AppText variant="caption" tabular style={styles.heroNegative}>
                    {`Out −${formatCurrency(totals.outflow)}`}
                  </AppText>
                  {totals.rewardPoints !== undefined ? (
                    <AppText variant="caption" tabular style={styles.points}>
                      {`${totals.rewardPoints < 0 ? '−' : '+'}${formatCurrency(Math.abs(totals.rewardPoints)).replace('₹', '')} pts`}
                    </AppText>
                  ) : null}
                </View>
                <AppText variant="caption" style={styles.onHeroMuted}>
                  {`${totals.count} ${totals.count === 1 ? 'transaction' : 'transactions'}${
                    totals.rewardPoints !== undefined ? ` · points from the ${totals.rewardPointsCount ?? 0} on a card statement` : ''
                  }`}
                </AppText>
              </>
            ) : null}
          </View>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Clear filters"
            hitSlop={8}
            style={({ pressed }) => [styles.scopeClose, pressed && styles.pressed]}
            onPress={() => setFilters(EMPTY_FILTERS)}
          >
            <X size={16} color={colors.onHero} />
          </Pressable>
        </View>
      ) : null}

      <View style={styles.searchRow}>
        <View style={styles.searchBox}>
          <Search size={17} color={colors.faint} />
          <TextInput
            value={search}
            onChangeText={setSearch}
            placeholder="Search payee, category, memo"
            placeholderTextColor={colors.faint}
            style={styles.searchInput}
          />
          {search ? (
            <Pressable accessibilityLabel="Clear search" hitSlop={8} onPress={() => setSearch('')}>
              <X size={16} color={colors.faint} />
            </Pressable>
          ) : null}
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={filterCount ? `Filters, ${filterCount} on` : 'Filters'}
          style={({ pressed }) => [styles.filterButton, filterCount > 0 && styles.filterButtonOn, pressed && styles.pressed]}
          onPress={() => setFiltersOpen(true)}
        >
          <SlidersHorizontal size={18} color={filterCount ? colors.background : colors.text} />
          {filterCount ? (
            <AppText variant="caption" weight="bold" style={styles.filterActiveText}>
              {filterCount}
            </AppText>
          ) : null}
        </Pressable>
      </View>

      <View style={styles.filters}>
        {quickChips.map((option) => (
          <Pressable
            key={option.id}
            style={[styles.filterChip, option.active && styles.filterChipActive]}
            onPress={() => onQuickChip(option.id)}
          >
            {option.id === 'review' ? <Sparkles size={12} color={option.active ? colors.background : colors.muted} /> : null}
            <AppText variant="caption" weight="semibold" style={option.active ? styles.filterActiveText : styles.filterText}>
              {option.label}
              {option.id === 'review' && reviewCount && !option.active ? ` ${reviewCount}` : ''}
            </AppText>
          </Pressable>
        ))}
      </View>

      <ActiveFilterChips filters={{ ...filters, pendingOnly: false }} onChange={(next) => setFilters({ ...next, pendingOnly: filters.pendingOnly })} />

      <SectionList
        sections={sections}
        keyExtractor={(item) => item.id ?? `${item.date}-${item.payeeName}-${item.amount}`}
        contentContainerStyle={styles.listContent}
        showsVerticalScrollIndicator={false}
        stickySectionHeadersEnabled={false}
        // a screen and a bit first, and fewer rows kept mounted off screen than the default 21 screens
        initialNumToRender={10}
        windowSize={9}
        refreshControl={
          <RefreshControl refreshing={pulling} onRefresh={onPull} tintColor={colors.primary} />
        }
        renderSectionHeader={({ section }) => (
          <View style={styles.dayHeader}>
            <AppText variant="caption" tone="faint">
              {formatRelativeDay(section.title)}
            </AppText>
            <View style={styles.dayRule} />
            {Math.round(section.total) !== 0 ? (
              <AppText variant="caption" tone="faint" tabular>
                {formatSignedCurrency(section.total, true)}
              </AppText>
            ) : null}
          </View>
        )}
        ListHeaderComponent={
          <>
            <BillList bills={bills} onOpen={(id) => void openTransaction(id)} />
            {loadError && shown.length > 0 ? (
              <Pressable accessibilityRole="button" style={styles.loadError} onPress={onPull}>
                <AppText variant="caption" tone="faint">
                  {`Couldn't refresh: ${loadError}. Tap to try again.`}
                </AppText>
              </Pressable>
            ) : null}
          </>
        }
        ListEmptyComponent={
          isListLoading && source.length === 0 ? (
            <View style={styles.scopedLoading}>
              <ActivityIndicator color={colors.primary} />
            </View>
          ) : (
            <EmptyState
              icon={<ReceiptText size={26} color={colors.primary} />}
              title={loadError ? "Couldn't load transactions" : filtered || search ? 'Nothing matches' : 'No transactions yet'}
              body={
                loadError
                  ? `${loadError}. Pull down to try again.`
                  : filters.pendingOnly && filterCount === 1
                    ? 'Every imported transaction has been reviewed.'
                    : filtered
                        ? 'No transactions match these filters.'
                        : 'Transactions from your accounts and Gmail imports will show up here.'
              }
            />
          )
        }
        ListFooterComponent={
          (filtered ? pages.isLoadingMore : loadingMore === 'pending') ? (
            <ActivityIndicator style={styles.footerSpinner} color={colors.primary} />
          ) : null
        }
        onEndReached={() => {
          if (filtered) void pages.loadMore();
          else if (nextCursor && loadingMore !== 'pending') dispatch(fetchAllTransactions({ cursor: nextCursor }));
        }}
        renderItem={({ item }) => <TransactionRow txn={item} tags={tags} categoryIds={filters.categoryIds} onPress={openTxn} onApprove={approveTxn} />}
      />

      {filtersOpen ? (
        <TransactionFilterSheet
          filters={filters}
          onClose={() => setFiltersOpen(false)}
          onApply={(next) => {
            setFilters(next);
            setFiltersOpen(false);
          }}
        />
      ) : null}

      {addingBill ? <AddBillSheet scanRequest={scanRequest} onAdd={bills.add} onClose={closeBill} /> : null}

      {draft ? (
        <TransactionEditor
          key={editorKey}
          initialDraft={draft}
          onClose={() => setDraft(null)}
          onSaved={() => {
            setDraft(null);
            void refreshLists();
          }}
        />
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: {
    gap: spacing.md
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md
  },
  scanButton: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    height: 42,
    marginLeft: 'auto',
    borderRadius: 21,
    paddingHorizontal: spacing.lg,
    backgroundColor: colors.surface
  },
  addButton: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    height: 42,
    borderRadius: 21,
    paddingHorizontal: spacing.lg,
    backgroundColor: colors.hero,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.heroBorder
  },
  onHero: {
    color: colors.onHero
  },
  onHeroMuted: {
    color: colors.onHeroMuted
  },
  heroPositive: {
    color: colors.heroPositive
  },
  heroNegative: {
    color: colors.heroNegative
  },
  points: {
    color: colors.warning
  },
  totalsRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    columnGap: spacing.md,
    rowGap: 2,
    marginTop: 2
  },
  pressed: {
    opacity: 0.7
  },
  scopeCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    borderRadius: radii.lg,
    backgroundColor: colors.hero,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.heroBorder,
    padding: 14,
    overflow: 'hidden'
  },
  scopeText: {
    flex: 1,
    minWidth: 0,
    gap: 2
  },
  scopeClose: {
    width: 34,
    height: 34,
    borderRadius: 17,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.heroControl
  },
  searchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  },
  filterButton: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 4,
    minWidth: 44,
    height: 44,
    borderRadius: 22,
    paddingHorizontal: spacing.md,
    backgroundColor: colors.surface
  },
  filterButtonOn: {
    backgroundColor: colors.text
  },
  searchBox: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 44,
    backgroundColor: colors.surface,
    borderRadius: radii.full,
    paddingHorizontal: spacing.lg
  },
  searchInput: {
    flex: 1,
    color: colors.text,
    fontSize: 15
  },
  filters: {
    flexDirection: 'row',
    gap: spacing.sm
  },
  filterChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    minHeight: 34,
    paddingHorizontal: spacing.md,
    borderRadius: radii.full,
    backgroundColor: colors.surface
  },
  filterChipActive: {
    backgroundColor: colors.text
  },
  filterText: {
    color: colors.muted
  },
  filterActiveText: {
    color: colors.background
  },
  listContent: {
    paddingBottom: tabBarClearance
  },
  dayHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingHorizontal: spacing.xs,
    paddingTop: spacing.md,
    paddingBottom: spacing.sm
  },
  dayRule: {
    flex: 1,
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.borderLight
  },
  loadError: {
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.xs
  },
  scopedLoading: {
    paddingVertical: spacing.xxl
  },
  footerSpinner: {
    paddingVertical: spacing.lg
  }
});
