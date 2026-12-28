import { useCallback, useEffect, useState } from 'react';
import { ActivityIndicator, Alert, Pressable, RefreshControl, SectionList, StyleSheet, View } from 'react-native';
import { useNavigation, useRoute, type RouteProp } from '@react-navigation/native';
import { Plus, ReceiptText, ScanLine } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { SearchField } from '../../../components/SearchField';
import { Screen } from '../../../components/Screen';
import { AppText } from '../../../components/AppText';
import { EmptyState } from '../../../components/EmptyState';
import { colors, spacing, tabBarClearance } from '../../../theme';
import type { AppTabParamList } from '../../../navigation/types';
import { apiClient } from '../../../utils/api';
import { errorText } from '../../../utils/errors';
import { fetchAllAccounts } from '../../accounts/store/accountSlice';
import { fetchAllPayees } from '../../payees/store/payeeSlice';
import { AddBillSheet } from '../components/AddBillSheet';
import { BillList } from '../components/BillList';
import { useBills } from '../hooks/useBills';
import type { Transaction } from '../types';
import { useTransactionEditor } from '../hooks/useTransactionEditor';
import { useTransactionList } from '../hooks/useTransactionList';
import { useApproveTransaction } from '../hooks/useApproveTransaction';
import { DayHeader } from '../components/DayHeader';
import { createDraft } from '../transactionDraft';
import { TransactionRow } from '../components/TransactionRow';
import { ActiveFilterChips } from '../components/ActiveFilterChips';
import { TransactionFilterSheet } from '../components/TransactionFilterSheet';
import { EMPTY_FILTERS, countActiveFilters, monthRange, type TransactionFilters } from '../filters';
import { FilteredTotal } from '../components/FilteredTotal';
import { FilterButton, ReviewChips } from '../components/TransactionFilterControls';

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
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const tags = useAppSelector((state) => state.tags.tags);
  const [search, setSearch] = useState('');
  const [filters, setFilters] = useState<TransactionFilters>(() =>
    route.params ? filtersFromParams(route.params) : EMPTY_FILTERS
  );
  const [filtersOpen, setFiltersOpen] = useState(false);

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

  const list = useTransactionList(filters, search);
  const { sections, error, refresh } = list;
  const filterCount = countActiveFilters(filters);

  const [pulling, setPulling] = useState(false);
  const onPull = useCallback(() => {
    setPulling(true);
    void refresh().finally(() => setPulling(false));
  }, [refresh]);

  const { openDraft, editor, editing } = useTransactionEditor(() => void refresh());
  const openTxn = useCallback((txn: Transaction) => openDraft(createDraft(txn)), [openDraft]);
  const approveTxn = useApproveTransaction(list.reloadFiltered);

  const [addingBill, setAddingBill] = useState(false);
  // counts the widget's asks to scan, so another tap scans again in an open sheet; 0 leaves it to the user
  const [scanRequest, setScanRequest] = useState(0);
  const open = params?.open;
  useEffect(() => {
    if (!open) return;
    navigation.setParams({ open: undefined } as never);
    if (editing) return; // never replace a transaction being typed
    if (open === 'add') {
      if (!addingBill) openDraft(createDraft());
      return;
    }
    setScanRequest((n) => n + 1);
    setAddingBill(true);
  }, [open, editing, addingBill, navigation, openDraft]);
  const closeBill = () => {
    setAddingBill(false);
    setScanRequest(0);
  };
  const bills = useBills(budgetId, () => {
    void refresh();
    void dispatch(fetchAllAccounts());
    void dispatch(fetchAllPayees());
  });
  const openTransaction = async (id: string) => {
    try {
      const { data } = await apiClient.get<{ data: Transaction[] }>(`transactions/normalized?id=${id}&limit=1`);
      if (!data?.[0]) throw new Error('It may have been deleted.');
      openTxn(data[0]);
    } catch (err) {
      Alert.alert("Couldn't open that transaction", errorText(err));
    }
  };

  return (
    <Screen scroll={false} style={layout.gapMd}>
      <View style={layout.rowBetween}>
        <AppText variant="title">Transactions</AppText>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Scan or upload a bill"
          style={({ pressed }) => [styles.scanButton, pressed && layout.pressed]}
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
          style={({ pressed }) => [styles.addButton, pressed && layout.pressed]}
          onPress={() => openDraft(createDraft())}
        >
          <Plus size={18} color={colors.onHero} />
          <AppText variant="caption" weight="semibold" style={layout.textOnHero}>
            Add
          </AppText>
        </Pressable>
      </View>

      {list.filtered ? <FilteredTotal totals={list.totals} onClear={() => setFilters(EMPTY_FILTERS)} /> : null}

      <View style={layout.rowSm}>
        <SearchField
          value={search}
          onChangeText={setSearch}
          placeholder="Search payee, category, memo"
          style={layout.fill}
        />
        <FilterButton count={filterCount} onPress={() => setFiltersOpen(true)} />
      </View>

      <ReviewChips
        pendingOnly={filters.pendingOnly}
        reviewCount={list.reviewCount}
        onChange={(pendingOnly) => setFilters((current) => ({ ...current, pendingOnly }))}
      />

      <ActiveFilterChips filters={filters} onChange={setFilters} />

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
        renderSectionHeader={({ section }) => <DayHeader date={section.title} total={section.total} />}
        ListHeaderComponent={
          <>
            <BillList bills={bills} onOpen={(id) => void openTransaction(id)} />
            {error && sections.length > 0 ? (
              <Pressable accessibilityRole="button" style={styles.loadError} onPress={onPull}>
                <AppText variant="caption" tone="faint">
                  {`Couldn't refresh: ${error}. Tap to try again.`}
                </AppText>
              </Pressable>
            ) : null}
          </>
        }
        ListEmptyComponent={
          list.isLoading ? (
            <View style={styles.scopedLoading}>
              <ActivityIndicator color={colors.primary} />
            </View>
          ) : (
            <EmptyState
              icon={<ReceiptText size={26} color={colors.primary} />}
              title={
                error ? "Couldn't load transactions" : list.filtered || search ? 'Nothing matches' : 'No transactions yet'
              }
              body={
                error
                  ? `${error}. Pull down to try again.`
                  : filters.pendingOnly && filterCount === 1
                    ? 'Every imported transaction has been reviewed.'
                    : list.filtered
                      ? 'No transactions match these filters.'
                      : 'Transactions from your accounts and Gmail imports will show up here.'
              }
            />
          )
        }
        ListFooterComponent={
          list.isLoadingMore ? (
            <ActivityIndicator style={styles.footerSpinner} color={colors.primary} />
          ) : null
        }
        onEndReached={list.loadMore}
        renderItem={({ item }) => (
          <TransactionRow
            txn={item}
            tags={tags}
            categoryIds={filters.categoryIds}
            onPress={openTxn}
            onApprove={approveTxn}
          />
        )}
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

      {editor}
    </Screen>
  );
}

const styles = StyleSheet.create({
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
  listContent: {
    paddingBottom: tabBarClearance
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
