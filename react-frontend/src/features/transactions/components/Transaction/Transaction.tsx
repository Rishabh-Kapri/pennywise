import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { shallowEqual } from 'react-redux';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { ArrowsLeftRightIcon } from '@phosphor-icons/react';
import { createTransaction, deleteTransactionById, fetchAllTransaction, loadTransactionList, updateTransaction, updateTransactionStatus, bulkApproveTransactions, bulkDeleteTransactions, fetchPendingApprovalCount, isVersionConflict, selectTransactionRows, updateTransactionLocation, locationFields, refreshTransactionList } from '@/features/transactions/store/transactionSlice';
import { LoadingState } from '@/utils';
import { apiClient, errorMessage, errorText, toast } from '@/utils';
import type { PaginationResponse } from '@/utils/common.constants';
import { Button } from '@/components/common';
import styles from './Transaction.module.css';
import { useHeader, useSidePanel } from '@/components/layout/slots';
import { formatBudgetAmount, formatPoints } from '@/utils/format';
import { selectAccountInfoFromId } from '@/features/accounts/store/accountSlice';
import { BankLogo } from '@/features/accounts/components/BankLogo/BankLogo';
import {
  BudgetAccountNames,
  LoanAccountNames,
  TrackingAccountNames,
} from '@/features/accounts/types/account.types';
import {
  TransactionStatus,
  type Transaction,
  type TransactionLocationDTO,
  type MonthGroupStats,
  type TransactionStatus as TransactionStatusType,
} from '../../types/transaction.types';
import {
  EMPTY_FILTERS,
  hasActiveFilters,
  type TransactionFilters,
  type TransactionsLocationState,
} from '../../types/filter.types';
import { TransactionSkeleton } from '@/features/transactions/components/TransactionSkeleton/TransactionSkeleton';
import { VirtualList } from '@/components/common/VirtualList/VirtualList';
import { TransactionRow } from '@/features/transactions/components/TransactionRow/TransactionRow';
import { TransactionDetailPanel } from '@/features/transactions/components/TransactionDetailPanel/TransactionDetailPanel';
import { fetchAllAccounts } from '@/features/accounts/store/accountSlice';
import { fetchAllPayees } from '@/features/payees/store/payeeSlice';
import { runJobAction } from '@/features/jobs/store/jobSlice';
import { ActiveFilterChips } from '@/features/transactions/components/TransactionFilterPanel/ActiveFilterChips';
import { TransactionFilterPanel } from '@/features/transactions/components/TransactionFilterPanel/TransactionFilterPanel';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { TransactionMobile } from '@/features/transactions/components/TransactionMobile/TransactionMobile';
import { AddBill } from '@/features/transactions/components/Bills/AddBill';
import { BillList } from '@/features/transactions/components/Bills/BillList';
import { useBills } from '@/features/transactions/components/Bills/useBills';
import { TransactionHeader, type MobileFilter } from '@/features/transactions/components/TransactionHeader/TransactionHeader';
import {
  approvedByEdit,
  parseInputValue,
  buildTransactionPayload,
  createEmptyTransaction,
  filterTransactions,
  getStickyHeaderForStartIndex,
  getTransactionColumns,
  getTransactionRowHeight,
  groupTransactions,
} from './transaction.helpers';
import { isSplit, splitProblem } from '../../split';
import { transactionNet } from '../../utils/amount';
import { useDebounce } from '@/hooks/useDebounce';
import { useFilteredTotals } from '../../hooks/useFilteredTotals';
import { useTransactionFacets } from '../../hooks/useTransactionFacets';

const accountTypeNames = new Map<string, string>(
  [...BudgetAccountNames, ...TrackingAccountNames, ...LoanAccountNames].map(({ value, name }) => [value, name]),
);
const accountTypeName = (type?: string) => (type && accountTypeNames.get(type)) || 'Account';

/** "Swiggy · −₹450", the line under a transaction toast. */
function describeTxn(txn: Transaction) {
  const inflow = Number(txn.inflow) || 0;
  const outflow = Number(txn.outflow) || 0;
  const amount = outflow ? `−${formatBudgetAmount(outflow)}` : `+${formatBudgetAmount(inflow)}`;
  return `${txn.payeeName || 'No payee'} · ${amount}`;
}

type StickyHeaderState = { label: string; stats: MonthGroupStats } | null;

function useIsMobile(breakpoint = 768) {
  const [isMobile, setIsMobile] = useState(() =>
    typeof window !== 'undefined' ? window.matchMedia(`(max-width: ${breakpoint}px)`).matches : false,
  );
  useEffect(() => {
    const mq = window.matchMedia(`(max-width: ${breakpoint}px)`);
    const handle = () => setIsMobile(mq.matches);
    handle();
    mq.addEventListener('change', handle);
    return () => mq.removeEventListener('change', handle);
  }, [breakpoint]);
  return isMobile;
}

function StickyMonthHeader({ stickyHeader }: { stickyHeader: NonNullable<StickyHeaderState> }) {
  return (
    <div className={styles.stickyHeaderOverlay}>
      <span className={styles.monthGroupLabel}>{stickyHeader.label}</span>
      <span className={styles.monthGroupStats}>
        <span className={styles.statCount}>
          {stickyHeader.stats.count} transaction{stickyHeader.stats.count !== 1 ? 's' : ''}
        </span>
        {stickyHeader.stats.totalOutflow > 0 && (
          <span className={styles.statOutflow}>-{formatBudgetAmount(stickyHeader.stats.totalOutflow)}</span>
        )}
        {stickyHeader.stats.totalInflow > 0 && (
          <span className={styles.statInflow}>+{formatBudgetAmount(stickyHeader.stats.totalInflow)}</span>
        )}
      </span>
    </div>
  );
}

// ── Main component ────────────────────────────────────────────────────────────

/** "+1,234 pts", or "−40 pts" when more points were taken back than earned. */

export function Transaction({ accountId, embedded = false }: { accountId?: string; embedded?: boolean } = {}) {
  const { setHeaderContent } = useHeader();
  const { setSidePanelContent } = useSidePanel();
  // /transactions/:id is a transaction, whose details open; an account's list
  // is embedded in Accounts with accountId.
  const { id: routeId } = useParams();
  const paramId = accountId ?? '';
  // Only the Transactions page puts the open transaction in the URL.
  const syncUrl = !embedded && !accountId;
  const dispatch = useAppDispatch();
  const transactions = useAppSelector(selectTransactionRows);
  const { loading, loadingMore, nextCursor, error, pendingApprovalCount } = useAppSelector(
    (state) => state.transactions,
  );
  const { name: accountName, balance: accountBal, type: accountType, bank: accountBank } = useAppSelector(
    (state) => selectAccountInfoFromId(state, paramId ?? ''),
    shallowEqual, // it builds a new object each time
  );
  const selectedBudget = useAppSelector(selectSelectedBudget);
  const selectedBudgetId = selectedBudget?.id ?? '';
  const selectedId = useRef<string | undefined>(undefined);
  const [selectedTxn, setSelectedTxn] = useState<Transaction | null>(null);
  selectedId.current = selectedTxn?.id;
  const [inlineEditingTxnId, setInlineEditingTxnId] = useState<string | null>(null);
  const [isDetailPanelOpen, setIsDetailPanelOpen] = useState(false);
  const [isAddingNew, setIsAddingNew] = useState(false);
  const [searchTerm, setSearchTerm] = useState('');
  const [mobileFilter, setMobileFilter] = useState<MobileFilter>('all');
  const [bulkSelectedIds, setBulkSelectedIds] = useState<Set<string>>(() => new Set());
  const [bulkDeleting, setBulkDeleting] = useState(false);
  const [bulkApproving, setBulkApproving] = useState(false);
  // Other screens can open this one pre-filtered (Payees → "View transactions").
  // Built once: useDebounce re-applies its seed whenever the seed's identity changes.
  const location = useLocation();
  const navigate = useNavigate();
  // Set while the add form holds an email from Jobs, cleared if it's abandoned.
  const dismissJobIdRef = useRef<string | null>(null);
  const [initialFilters] = useState<TransactionFilters>(() => {
    const payee = (location.state as TransactionsLocationState | null)?.payeeFilter;
    return payee ? { ...EMPTY_FILTERS, payeeIds: [payee.id], payeeNames: [payee.name] } : EMPTY_FILTERS;
  });
  const [filters, setFilters] = useDebounce<TransactionFilters>(initialFilters, 250);
  // The list's query: the filters plus the account an account page is scoped to.
  const listArgs = useMemo(() => {
    const { accountIds, categoryIds, payeeIds, tagIds, note, dateFrom, dateTo, pendingOnly } = filters;
    return {
      accountIds: paramId ? [paramId] : accountIds,
      categoryIds,
      payeeIds,
      tagIds,
      note,
      startDate: dateFrom,
      endDate: dateTo,
      status: pendingOnly ? TransactionStatus.UNAPPROVED : undefined,
    };
  }, [filters, paramId]);
  const listArgsRef = useRef(listArgs);
  listArgsRef.current = listArgs;
  // The query the page opened with, so the filter effect below doesn't load it again.
  const openedWithRef = useRef<typeof listArgs | null>(null);
  // The filter fields stay folded behind the toolbar's Filters button until asked for.
  const [filtersOpen, setFiltersOpen] = useState(() => hasActiveFilters(initialFilters));
  const [stickyHeader, setStickyHeader] = useState<StickyHeaderState>(null);
  const cols = useMemo(() => getTransactionColumns(paramId, filters.categoryIds), [paramId, filters.categoryIds]);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const isMobile = useIsMobile();

  const resetSelectedTxn = useCallback(() => {
    dismissJobIdRef.current = null;
    setSelectedTxn(null);
    setInlineEditingTxnId(null);
    setIsDetailPanelOpen(false);
    setIsAddingNew(false);
    setSidePanelContent(null);
  }, [setSidePanelContent]);

  useEffect(() => {
    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') resetSelectedTxn();
    };
    resetSelectedTxn();
    openedWithRef.current = listArgsRef.current;
    dispatch(loadTransactionList(listArgsRef.current));
    document.addEventListener('keydown', handleEscape);
    return () => {
      document.removeEventListener('keydown', handleEscape);
      setSidePanelContent(null);
    };
  }, [paramId, selectedBudgetId, dispatch, resetSelectedTxn, setSidePanelContent]);

  // Runs after the reset above, so the form it opens stays open.
  useEffect(() => {
    const state = location.state as TransactionsLocationState | null;
    if (!state?.prefill) return;
    setSelectedTxn({
      ...createEmptyTransaction({ budgetId: selectedBudgetId, accountId: paramId, balance: 0 }),
      ...state.prefill,
    });
    setIsDetailPanelOpen(true);
    setIsAddingNew(true);
    dismissJobIdRef.current = state.dismissJobId ?? null;
    // Otherwise a reload or the back button would open the form again.
    navigate(location.pathname, { replace: true, state: null });
  }, [location.pathname, location.state, navigate, paramId, selectedBudgetId]);

  const handleTxnSelect = useCallback(
    (index: number, txn: Transaction | null) => {
      if (isAddingNew) return; // don't overwrite add-new mode
      setInlineEditingTxnId(null);
      setIsDetailPanelOpen(Boolean(txn));
      setIsAddingNew(false);
      setSelectedTxn(txn);
      void index; // originalIndex carried in ListItem, not needed here
    },
    [isAddingNew],
  );

  const handleInlineTxnEdit = useCallback(
    (index: number, txn: Transaction | null) => {
      if (isAddingNew) return;
      setInlineEditingTxnId(txn?.id ?? null);
      setIsDetailPanelOpen(false);
      setIsAddingNew(false);
      setSelectedTxn(txn);
      void index;
    },
    [isAddingNew],
  );

  // ── The open transaction ↔ /transactions/:id ──────────────────────────────
  // Each side remembers the last value it saw, so a change made by the other
  // side (opening from a link, or the URL following a click) isn't acted on twice.
  const allAccounts = useAppSelector((state) => state.accounts.allAccounts);
  const accountsRef = useRef(allAccounts);
  accountsRef.current = allAccounts;
  const routeTxnId = syncUrl ? routeId : undefined;
  const openTxnId = isDetailPanelOpen && !isAddingNew ? (selectedTxn?.id ?? undefined) : undefined;
  const seenRoute = useRef<string | undefined>(undefined);
  const seenOpen = useRef<string | undefined>(undefined);
  const loadingRoute = useRef<string | undefined>(undefined);

  // URL → panel: a link (or Back/Forward) names a transaction to open.
  useEffect(() => {
    if (!syncUrl || routeTxnId === seenRoute.current) return;
    seenRoute.current = routeTxnId;
    if (!routeTxnId) {
      loadingRoute.current = undefined;
      if (openTxnId) {
        seenOpen.current = undefined;
        setSelectedTxn(null);
        setIsDetailPanelOpen(false);
      }
      return;
    }
    if (routeTxnId === openTxnId) return;

    // An old link to an account's transactions: that list lives in Accounts now.
    const toAccount = () => {
      if (!accountsRef.current.some((a) => a.id === routeTxnId)) return false;
      navigate(`/accounts?account=${routeTxnId}`, { replace: true });
      return true;
    };
    if (toAccount()) return;

    loadingRoute.current = routeTxnId;
    apiClient
      .get<PaginationResponse<Transaction[]>>(`transactions/normalized?id=${encodeURIComponent(routeTxnId)}&limit=1`)
      .then((res) => {
        if (loadingRoute.current !== routeTxnId) return; // the URL moved on
        const txn = res.data?.[0];
        if (!txn) {
          if (toAccount()) return;
          toast.error("Couldn't find that transaction", { description: 'It may have been deleted.' });
          navigate('/transactions', { replace: true });
          return;
        }
        loadingRoute.current = undefined;
        seenOpen.current = txn.id;
        setInlineEditingTxnId(null);
        setIsAddingNew(false);
        setSelectedTxn(txn);
        setIsDetailPanelOpen(true);
      })
      .catch((err) => {
        if (loadingRoute.current !== routeTxnId) return;
        toast.error("Couldn't open that transaction", { description: errorMessage(err, 'Try again.') });
      });
  }, [syncUrl, routeTxnId, openTxnId, navigate]);

  // Panel → URL: opening, switching and closing details update the address.
  useEffect(() => {
    if (!syncUrl || openTxnId === seenOpen.current) return;
    seenOpen.current = openTxnId;
    if (openTxnId && openTxnId !== routeTxnId) {
      seenRoute.current = openTxnId;
      // switching between transactions replaces, so Back leaves the page
      navigate(`/transactions/${openTxnId}`, { replace: Boolean(routeTxnId) });
    } else if (!openTxnId && seenRoute.current && loadingRoute.current !== seenRoute.current) {
      // BrowserRouter can still be committing the detail navigation when a
      // quick save closes the panel. Clear the requested route even when
      // useParams still reports the list, or reload will reopen the editor.
      seenRoute.current = undefined;
      navigate('/transactions');
    }
  }, [syncUrl, openTxnId, routeTxnId, navigate]);

  const handleSelectedTxnChange = useCallback((key: keyof Transaction, value: Transaction[keyof Transaction]) => {
    setSelectedTxn((prev) => {
      if (!prev) return null;
      return { ...prev, [key]: value };
    });
  }, []);

  // Reload the list on conflict. Keep the open draft pinned to its original
  // version until the user reopens the transaction.
  const writeError = useCallback(
    (err: unknown) => {
      if (!isVersionConflict(err)) return errorMessage(err, 'Please try again.');
      dispatch(refreshTransactionList());
      return errorText('TRANSACTION_VERSION_CONFLICT');
    },
    [dispatch],
  );

  const handleLocationChange = useCallback(async (location: TransactionLocationDTO) => {
    if (!selectedTxn?.id) return;
    const { id, version, pendingEditId } = selectedTxn;
    try {
      const saved = await dispatch(updateTransactionLocation({ id, version, pendingEditId, location })).unwrap();
      setSelectedTxn((current) => {
        if (current?.id !== id || saved.id !== id || !saved.version || (current.version ?? 0) >= saved.version) return current;
        return { ...current, ...locationFields(saved), pendingEditId: undefined };
      });
    } catch (err) {
      throw new Error(writeError(err));
    }
  }, [dispatch, selectedTxn, writeError]);

  const handleAutoSave = useCallback(
    (overrides: Partial<Transaction>) => {
      if (!selectedTxn?.id || isAddingNew) return;
      if (Object.entries(overrides).every(([key, value]) => (selectedTxn[key as keyof Transaction] ?? '') === (value ?? ''))) return;
      const optimisticTxn = approvedByEdit({ ...selectedTxn, ...overrides });
      const request = dispatch(updateTransaction({
        payload: buildTransactionPayload(optimisticTxn),
        optimisticTransaction: optimisticTxn,
      }));
      request.unwrap()
        .then((saved) => {
          // Another editor might have opened from this optimistic row while
          // the save was running. Only that editor has incorporated this edit.
          setSelectedTxn((current) => current?.pendingEditId === request.requestId
            ? { ...current, version: saved.version, pendingEditId: undefined }
            : current);
          toast.success('Changes saved', { description: describeTxn(optimisticTxn) });
        })
        .catch((err) => {
          toast.error("Couldn't save your change", { description: writeError(err) });
        });
    },
    [selectedTxn, isAddingNew, dispatch, writeError],
  );

  const handleInputBlur = useCallback(
    (key: keyof Transaction, value: string | number) => {
      if (!selectedTxn || (key !== 'note' && !value)) return;
      let changes: Partial<Transaction>;
      try {
        changes = parseInputValue(key, value);
      } catch {
        toast.error("That amount doesn't add up", { description: 'Use a number or a sum like 1200+300.' });
        return;
      }
      handleAutoSave(changes);
    },
    [selectedTxn, handleAutoSave],
  );

  const [addingBill, setAddingBill] = useState(false);
  const bills = useBills(selectedBudgetId, () => {
    dispatch(fetchAllTransaction(listArgs));
    dispatch(fetchPendingApprovalCount(paramId));
    dispatch(fetchAllAccounts());
    dispatch(fetchAllPayees());
  });

  const addTransaction = useCallback(() => {
    dismissJobIdRef.current = null;
    setSelectedTxn(
      createEmptyTransaction({
        budgetId: selectedBudgetId,
        accountId: paramId,
        balance: transactions[0]?.balance ?? 0,
      }),
    );
    setIsDetailPanelOpen(true);
    setIsAddingNew(true);
  }, [selectedBudgetId, transactions, paramId]);

  const handleSave = useCallback(async () => {
    if (!selectedTxn) return;
    if (!selectedTxn.accountId) {
      toast.warning('Pick an account', { description: 'Every transaction belongs to an account.' });
      return;
    }
    const problem = splitProblem(transactionNet(selectedTxn), selectedTxn.categoryParts);
    if (problem) {
      toast.warning('Finish the split first', { description: problem });
      return;
    }
    try {
      if (isAddingNew) {
        const payload = buildTransactionPayload(selectedTxn);
        await dispatch(createTransaction(payload)).unwrap();
        toast.success('Transaction added', { description: describeTxn(selectedTxn) });
        if (dismissJobIdRef.current) {
          // The transaction is saved either way; the email just stays in Jobs.
          dispatch(runJobAction({ id: dismissJobIdRef.current, action: 'dismiss' }));
        }
        dispatch(fetchAllTransaction(listArgs));
      } else {
        const optimisticTxn = approvedByEdit(selectedTxn);
        await dispatch(
          updateTransaction({
            payload: buildTransactionPayload(optimisticTxn),
            optimisticTransaction: optimisticTxn,
          }),
        ).unwrap();
        toast.success('Transaction updated', { description: describeTxn(selectedTxn) });
      }
      if (selectedId.current === selectedTxn.id) resetSelectedTxn();
    } catch (err) {
      toast.error(isAddingNew ? "Couldn't add the transaction" : "Couldn't update the transaction", {
        description: writeError(err),
      });
    }
  }, [selectedTxn, isAddingNew, dispatch, listArgs, resetSelectedTxn, writeError]);

  const handleDelete = useCallback(async () => {
    if (!selectedTxn?.id) return;
    try {
      await dispatch(deleteTransactionById({ id: selectedTxn.id, version: selectedTxn.version, pendingEditId: selectedTxn.pendingEditId })).unwrap();
      dispatch(fetchAllTransaction(listArgs));
      toast.success('Transaction deleted', { description: describeTxn(selectedTxn) });
      if (selectedId.current === selectedTxn.id) resetSelectedTxn();
    } catch (err) {
      toast.error("Couldn't delete the transaction", { description: writeError(err) });
    }
  }, [selectedTxn, dispatch, listArgs, resetSelectedTxn, writeError]);

  const handleStatusChange = useCallback(
    async (
      status: Extract<TransactionStatusType, typeof TransactionStatus.APPROVED | typeof TransactionStatus.REJECTED>,
    ) => {
      if (!selectedTxn?.id) return;
      try {
        await dispatch(updateTransactionStatus({ id: selectedTxn.id, version: selectedTxn.version, pendingEditId: selectedTxn.pendingEditId, status })).unwrap();
        toast.success(status === TransactionStatus.APPROVED ? 'Transaction approved' : 'Transaction rejected', {
          description: describeTxn(selectedTxn),
        });
        if (selectedId.current === selectedTxn.id) resetSelectedTxn();
      } catch (err) {
        toast.error(
          status === TransactionStatus.APPROVED ? "Couldn't approve the transaction" : "Couldn't reject the transaction",
          { description: writeError(err) },
        );
      }
    },
    [selectedTxn, dispatch, resetSelectedTxn, writeError],
  );

  const handlePanelSelectChange = useCallback(
    (idKey: keyof Transaction, nameKey: keyof Transaction) => (id: string, name: string) => {
      const isClearingCategory = idKey === 'categoryId' && !id && !name;
      handleSelectedTxnChange(idKey, isClearingCategory ? null : id);
      handleSelectedTxnChange(nameKey, isClearingCategory ? null : name);
    },
    [handleSelectedTxnChange],
  );

  const filteredTransactions = useMemo(() => {
    const search = searchTerm.trim().toLowerCase();
    const matching = new Set(
      search ? categories.filter((c) => c.name.toLowerCase().includes(search)).map((c) => c.id) : undefined,
    );
    const scopedTransactions = transactions.filter((transaction) =>
      (!paramId || transaction.accountId === paramId) &&
      // Drops a row as soon as it's approved, without reloading the list.
      (!filters.pendingOnly || transaction.status === TransactionStatus.UNAPPROVED) &&
      (!search || [transaction.payeeName, transaction.categoryName, transaction.note, transaction.accountName]
        .some((value) => value?.toLowerCase().includes(search)) ||
        (isSplit(transaction.categoryParts) && transaction.categoryParts.some((part) => matching.has(part.categoryId)))),
    );
    return filterTransactions(scopedTransactions, mobileFilter);
  }, [transactions, mobileFilter, paramId, searchTerm, filters.pendingOnly, categories]);

  const listItems = useMemo(
    () => groupTransactions(filteredTransactions, filters.categoryIds),
    [filteredTransactions, filters.categoryIds],
  );

  // Only rows on screen count, so a delete can't reach one a search has hidden.
  const visibleIds = useMemo(
    () => filteredTransactions.flatMap((transaction) => (transaction.id ? [transaction.id] : [])),
    [filteredTransactions],
  );
  const bulkIds = useMemo(() => visibleIds.filter((id) => bulkSelectedIds.has(id)), [visibleIds, bulkSelectedIds]);
  const allBulkSelected = visibleIds.length > 0 && bulkIds.length === visibleIds.length;
  // Only unapproved rows can be approved; the rest of a selection is left as it is.
  const bulkApprovableIds = useMemo(
    () =>
      filteredTransactions.flatMap((transaction) =>
        transaction.id && bulkSelectedIds.has(transaction.id) && transaction.status === TransactionStatus.UNAPPROVED
          ? [transaction.id]
          : [],
      ),
    [filteredTransactions, bulkSelectedIds],
  );

  const handleBulkToggle = useCallback((id: string) => {
    setBulkSelectedIds((current) => {
      const next = new Set(current);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }, []);

  useEffect(() => {
    // An empty selection is kept as it is: a new one would draw every row again.
    setBulkSelectedIds((current) => (current.size > 0 ? new Set() : current));
  }, [filters, paramId, selectedBudgetId]);
  const isLoadingMore = loadingMore === LoadingState.PENDING;

  const rowProps = useMemo(
    () => ({
      paramId,
      listItems,
      cols,
      isAddingNew,
      selectedTxn,
      inlineEditingTxnId,
      handleTxnSelect,
      handleInlineTxnEdit,
      handleInputBlur,
      onAutoSave: handleAutoSave,
      bulkSelectedIds,
      onBulkToggle: handleBulkToggle,
    }),
    [
      paramId,
      listItems,
      cols,
      isAddingNew,
      selectedTxn,
      inlineEditingTxnId,
      handleTxnSelect,
      handleInlineTxnEdit,
      handleInputBlur,
      handleAutoSave,
      bulkSelectedIds,
      handleBulkToggle,
    ],
  );

  const dynamicRowHeight = useCallback(
    (index: number) => getTransactionRowHeight(isMobile, listItems[index]),
    [isMobile, listItems],
  );


  const filtersActive = hasActiveFilters(filters);
  const filteredTotals = useFilteredTotals(listArgs, filtersActive && !embedded, transactions);
  // What the results hold, listed first in the tray's payee, account and tag menus.
  const facets = useTransactionFacets(listArgs, filtersOpen, transactions);
  const filteredNet = filteredTotals ? filteredTotals.inflow - filteredTotals.outflow : 0;

  const loadMoreTransactions = useCallback(() => {
    if (!nextCursor || loadingMore === LoadingState.PENDING || loading === LoadingState.PENDING) {
      return;
    }
    dispatch(fetchAllTransaction({ ...listArgs, cursor: nextCursor }));
  }, [dispatch, listArgs, loading, loadingMore, nextCursor]);

  const handleBulkDelete = useCallback(async () => {
    const count = bulkIds.length;
    const label = `${count} transaction${count === 1 ? '' : 's'}`;
    if (!window.confirm(`Delete ${label}? A transfer's other side is deleted with it.`)) return;
    setBulkDeleting(true);
    try {
      await dispatch(bulkDeleteTransactions(bulkIds)).unwrap();
      toast.success(`${label} deleted`);
      if (selectedTxn?.id && bulkIds.includes(selectedTxn.id)) resetSelectedTxn();
      setBulkSelectedIds(new Set());
      dispatch(fetchAllTransaction(listArgs));
      dispatch(fetchAllAccounts());
    } catch (err) {
      toast.error(`Couldn't delete ${label}`, { description: errorMessage(err, 'Nothing was deleted. Please try again.') });
    } finally {
      setBulkDeleting(false);
    }
  }, [bulkIds, dispatch, listArgs, resetSelectedTxn, selectedTxn?.id]);

  const handleBulkApprove = useCallback(async () => {
    const ids = bulkApprovableIds;
    const label = `${ids.length} transaction${ids.length === 1 ? '' : 's'}`;
    setBulkApproving(true);
    try {
      await dispatch(bulkApproveTransactions(ids)).unwrap();
      toast.success(`${label} approved`);
      if (selectedTxn?.id && ids.includes(selectedTxn.id)) resetSelectedTxn();
      setBulkSelectedIds(new Set());
    } catch (err) {
      toast.error(errorMessage(err, 'Approval failed. Check the selected transactions.'));
    } finally {
      dispatch(fetchAllTransaction(listArgs));
      setBulkApproving(false);
    }
  }, [bulkApprovableIds, dispatch, listArgs, resetSelectedTxn, selectedTxn?.id]);

  const handleRowsRendered = useCallback(
    ({ startIndex, stopIndex }: { startIndex: number; stopIndex: number }) => {
      setStickyHeader(getStickyHeaderForStartIndex(listItems, startIndex));
      if (stopIndex >= listItems.length - 3) {
        loadMoreTransactions();
      }
    },
    [listItems, loadMoreTransactions],
  );

  useEffect(() => {
    if (openedWithRef.current === listArgs) return;
    const timer = setTimeout(() => dispatch(fetchAllTransaction(listArgs)), 500);

    return () => {
      clearTimeout(timer);
    };
  }, [listArgs, dispatch, selectedBudgetId]);

  // Every reload and edit, including websocket updates, ends by setting loading to SUCCESS.
  useEffect(() => {
    if (loading === LoadingState.SUCCESS) dispatch(fetchPendingApprovalCount(paramId));
  }, [dispatch, loading, paramId, selectedBudgetId]);

  // The page draws its own title and toolbar (as Budget does), so the shared header slot stays empty.
  useEffect(() => {
    if (embedded) return;
    setHeaderContent(null);
  }, [setHeaderContent, embedded]);

  // Sync detail panel into the side panel slot whenever selected txn changes
  useEffect(() => {
    if ((!selectedTxn || !isDetailPanelOpen) && !isAddingNew) {
      setSidePanelContent(null);
      return;
    }
    setSidePanelContent(
      <TransactionDetailPanel
        key={selectedTxn?.id}
        onLocationChange={handleLocationChange}
        selectedTxn={selectedTxn}
        isAddingNew={isAddingNew}
        onChange={handleSelectedTxnChange}
        onSelectChange={handlePanelSelectChange}
        onSave={handleSave}
        onDelete={handleDelete}
        onClose={resetSelectedTxn}
        onStatusChange={handleStatusChange}
      />,
    );
  }, [
    selectedTxn,
    inlineEditingTxnId,
    isDetailPanelOpen,
    isAddingNew,
    paramId,
    setSidePanelContent,
    handleSelectedTxnChange,
    handlePanelSelectChange,
    handleLocationChange,
    handleSave,
    handleDelete,
    resetSelectedTxn,
    handleStatusChange,
  ]);

  return (
    <div className={`${styles.page} ${embedded ? '' : styles.standalonePage}`}>
      {!embedded && (
        <header className={styles.pageTop}>
          <div className={styles.titleBlock}>
            {paramId ? (
              <BankLogo name={accountName} bank={accountBank} type={accountType} size="lg" />
            ) : (
              <span className={styles.titleIcon}>
                <ArrowsLeftRightIcon size={22} weight="bold" />
              </span>
            )}
            <div className={styles.titleText}>
              <span className={styles.titleEyebrow}>{paramId ? accountTypeName(accountType) : selectedBudget?.name || 'All accounts'}</span>
              <h1>{paramId ? accountName : 'Transactions'}</h1>
            </div>
          </div>
          <dl className={styles.pageStats}>
            {filtersActive ? (
              <div
                className={styles.filteredStat}
                tabIndex={0}
                aria-describedby="filtered-total-breakdown">
                <dt>Filtered total</dt>
                <dd className={filteredNet < 0 ? styles.negative : undefined}>
                  {filteredTotals ? formatBudgetAmount(filteredNet) : '…'}
                </dd>
                {filteredTotals?.rewardPoints !== undefined && (
                  <dd className={styles.pointsStat}>{formatPoints(filteredTotals.rewardPoints)}</dd>
                )}
                {filteredTotals && (
                  <div id="filtered-total-breakdown" role="tooltip" className={styles.totalsTooltip}>
                    <div className={styles.totalsLine}>
                      <span>Inflow</span>
                      <span className={styles.inflow}>+{formatBudgetAmount(filteredTotals.inflow)}</span>
                    </div>
                    <div className={styles.totalsLine}>
                      <span>Outflow</span>
                      <span className={styles.outflow}>−{formatBudgetAmount(filteredTotals.outflow)}</span>
                    </div>
                    <div className={`${styles.totalsLine} ${styles.totalsNet}`}>
                      <span>Net</span>
                      <span>{formatBudgetAmount(filteredNet)}</span>
                    </div>
                    {filteredTotals.rewardPoints !== undefined && (
                      <div className={`${styles.totalsLine} ${styles.totalsPoints}`}>
                        <span>Reward points</span>
                        <span>{formatPoints(filteredTotals.rewardPoints)}</span>
                      </div>
                    )}
                    <p className={styles.totalsCount}>
                      {filteredTotals.count} {filteredTotals.count === 1 ? 'transaction' : 'transactions'}
                      {filteredTotals.rewardPoints !== undefined &&
                        ` · points from the ${filteredTotals.rewardPointsCount} on a card statement`}
                    </p>
                  </div>
                )}
              </div>
            ) : (
              <div>
                <dt>{paramId ? 'Balance' : 'Net balance'}</dt>
                <dd className={accountBal < 0 ? styles.negative : undefined}>{formatBudgetAmount(accountBal)}</dd>
              </div>
            )}
          </dl>
        </header>
      )}
      <div className={styles.toolbar}>
        <TransactionHeader
          name={accountName}
          balance={accountBal}
          onTxnAdd={addTransaction}
          onBillAdd={() => setAddingBill(true)}
          searchTerm={searchTerm}
          onSearchChange={setSearchTerm}
          mobileFilter={mobileFilter}
          onMobileFilterChange={setMobileFilter}
          showSummary={false}
          pendingApproval={{
            count: pendingApprovalCount,
            active: filters.pendingOnly,
            onToggle: () => setFilters((current) => ({ ...current, pendingOnly: !current.pendingOnly })),
          }}
          filterToggle={{
            open: filtersOpen,
            active: hasActiveFilters(filters),
            onToggle: () => setFiltersOpen((open) => !open),
          }}
        />
        {filtersOpen && (
          <div className={styles.filterCard}>
            <TransactionFilterPanel
              filters={filters}
              onChange={setFilters}
              hideAccountFilter={Boolean(paramId)}
              facets={facets}
            />
          </div>
        )}
        <ActiveFilterChips filters={filters} onChange={setFilters} hideAccounts={Boolean(paramId)} />
      </div>
      <div className={styles.bills}>
        <BillList bills={bills} />
      </div>
      {addingBill && <AddBill accountId={paramId} onAdd={bills.add} onClose={() => setAddingBill(false)} />}
      {loading === LoadingState.PENDING && transactions.length === 0 && <TransactionSkeleton />}
      {error && <div className={styles.errorBanner}>{error}</div>}
      {loading === LoadingState.SUCCESS && filteredTransactions.length === 0 && (
        transactions.length === 0 && !hasActiveFilters(filters) ? (
          <p className={styles.emptyMessage}>
            No transactions yet. Bank alert emails show up here on their own once an AI provider is connected in{' '}
            <Link to="/settings?section=ai">Settings → AI</Link>; you can also add one by hand.
          </p>
        ) : (
          <p className={styles.emptyMessage}>No transactions match this view.</p>
        )
      )}
      {(loading !== LoadingState.PENDING || transactions.length > 0) && (
        <div className={`${styles.wrapper} ${paramId ? styles.specificAccount : styles.allAccounts} ${styles.listWrapper}`}>
          {isMobile ? (
            <TransactionMobile
              transactions={filteredTransactions}
              selectedTransactionId={selectedTxn?.id}
              showAccountName={!paramId}
              categoryIds={filters.categoryIds}
              onSelectTransaction={handleTxnSelect}
            />
          ) : (
            <div className={styles.listArea}>
              <div className={styles.headerContainer}>
                <label className={styles.bulkCell}>
                  <input
                    type="checkbox"
                    className={styles.bulkCheckbox}
                    aria-label="Select all loaded transactions"
                    checked={allBulkSelected}
                    disabled={visibleIds.length === 0}
                    ref={(input) => {
                      if (input) input.indeterminate = bulkIds.length > 0 && !allBulkSelected;
                    }}
                    onChange={() => setBulkSelectedIds(new Set(allBulkSelected ? [] : visibleIds))}
                  />
                </label>
                {cols.map((col) => (
                  <div key={col.key} style={{ ...col.layout }} className={col.headerClassName?.join(' ')}>
                    {col.label}
                  </div>
                ))}
              </div>
              <div className={`${styles.txnContainer} ${isLoadingMore ? styles.txnContainerLoadingMore : ''}`}>
                {stickyHeader && <StickyMonthHeader stickyHeader={stickyHeader} />}
                <VirtualList
                  className={styles.virtualList}
                  rowCount={listItems.length}
                  rowHeight={dynamicRowHeight}
                  rowComponent={TransactionRow}
                  rowProps={rowProps}
                  onRowsRendered={handleRowsRendered}
                />
                {isLoadingMore && (
                  <div
                    className={styles.bottomLoader}
                    role="status"
                    aria-live="polite"
                    aria-label="Loading more transactions">
                    <span className={styles.loaderSpinner} />
                  </div>
                )}
              </div>
              {bulkIds.length > 0 && (
                <div className={styles.bulkBar} role="toolbar" aria-label="Selected transactions">
                  <span className={styles.bulkCount}>{bulkIds.length} selected</span>
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={bulkDeleting || bulkApproving}
                    onClick={() => setBulkSelectedIds(new Set())}>
                    Clear
                  </Button>
                  <Button
                    variant="primary"
                    size="sm"
                    disabled={bulkDeleting || bulkApproving || bulkApprovableIds.length === 0}
                    title={
                      bulkApprovableIds.length === 0 ? 'None of the selected transactions need approval' : undefined
                    }
                    onClick={() => void handleBulkApprove()}
                  >
                    {bulkApproving
                      ? 'Approving…'
                      : `Approve${bulkApprovableIds.length > 0 ? ` (${bulkApprovableIds.length})` : ''}`}
                  </Button>
                  <Button
                    variant="danger"
                    size="sm"
                    disabled={bulkDeleting || bulkApproving}
                    onClick={() => void handleBulkDelete()}>
                    {bulkDeleting ? 'Deleting…' : 'Delete'}
                  </Button>
                </div>
              )}
            </div>
          )}
        </div>
      )}
      {isMobile && nextCursor && (
        <button type="button" onClick={loadMoreTransactions} disabled={isLoadingMore || loading === LoadingState.PENDING}>
          {isLoadingMore ? 'Loading…' : 'Load more transactions'}
        </button>
      )}
    </div>
  );
}
