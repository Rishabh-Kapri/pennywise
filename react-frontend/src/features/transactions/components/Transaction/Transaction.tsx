import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { useAppSelector } from '@/app/hooks';
import { useSidePanel } from '@/components/layout/slots';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { useIsMobile } from '@/hooks/useIsMobile';
import { LoadingState } from '@/utils';
import { useBulkSelection } from '../../hooks/useBulkSelection';
import { useFilteredTotals } from '../../hooks/useFilteredTotals';
import { useOpenTransaction } from '../../hooks/useOpenTransaction';
import { useTransactionFacets } from '../../hooks/useTransactionFacets';
import { useTransactionList } from '../../hooks/useTransactionList';
import { useTransactionRoute } from '../../hooks/useTransactionRoute';
import { useTransactionSaves } from '../../hooks/useTransactionSaves';
import { selectTransactionRows } from '../../store/transactionSlice';
import { hasActiveFilters } from '../../types/filter.types';
import { filterTransactions } from '../../utils/transactionRows';
import { Bills } from '../Bills/Bills';
import { TransactionDetailPanel } from '../TransactionDetailPanel/TransactionDetailPanel';
import { ActiveFilterChips } from '../TransactionFilterPanel/ActiveFilterChips';
import { TransactionFilterPanel } from '../TransactionFilterPanel/TransactionFilterPanel';
import { TransactionHeader, type MobileFilter } from '../TransactionHeader/TransactionHeader';
import { TransactionMobile } from '../TransactionMobile/TransactionMobile';
import { TransactionSkeleton } from '../TransactionSkeleton/TransactionSkeleton';
import { BulkBar } from './BulkBar';
import { TransactionPageHeader } from './TransactionPageHeader';
import { TransactionTable } from './TransactionTable';
import styles from './Transaction.module.css';

/** The Transactions page, or one account's list inside Accounts when given its id. */
export function Transaction({ accountId = '' }: { accountId?: string }) {
  const isPage = !accountId;
  const { setSidePanelContent } = useSidePanel();
  const budgetId = useAppSelector(selectSelectedBudget)?.id ?? '';
  const transactions = useAppSelector(selectTransactionRows);
  const { loading, loadingMore, nextCursor, error, pendingApprovalCount } = useAppSelector(
    (state) => state.transactions,
  );
  const open = useOpenTransaction(accountId, budgetId);
  useTransactionRoute(isPage, open);
  const { filters, setFilters, listArgs, reload, loadMore } = useTransactionList(accountId, budgetId);
  const saves = useTransactionSaves(open, transactions, budgetId);

  const [searchTerm, setSearchTerm] = useState('');
  const [mobileFilter, setMobileFilter] = useState<MobileFilter>('all');
  const { pendingOnly, categoryIds } = filters;
  const categories = useAppSelector((state) => state.categories.allCategories);
  const visible = useMemo(
    () => filterTransactions(transactions, { accountId, pendingOnly, search: searchTerm, mobileFilter, categories }),
    [transactions, accountId, pendingOnly, searchTerm, mobileFilter, categories],
  );
  const selection = useBulkSelection(visible, { accountId, budgetId, filters }, open, reload);

  const isFiltered = hasActiveFilters(filters);
  // The filter fields stay folded behind the toolbar's Filters button until asked for.
  const [filtersOpen, setFiltersOpen] = useState(isFiltered);
  const filteredTotals = useFilteredTotals(listArgs, isFiltered && isPage, transactions);
  // What the results hold, listed first in the tray's payee, account and tag menus.
  const facets = useTransactionFacets(listArgs, filtersOpen, transactions);

  const [addingBill, setAddingBill] = useState(false);
  const isMobile = useIsMobile();
  const isLoading = loading === LoadingState.PENDING;
  const isLoadingMore = loadingMore === LoadingState.PENDING;

  const { txn: openTxn, isDetailOpen, isAddingNew, change, payerSaved, reset } = open;
  const { save, remove, setStatus, saveLocation } = saves;
  useEffect(() => {
    if (!openTxn || !isDetailOpen) {
      setSidePanelContent(null);
      return;
    }
    setSidePanelContent(
      <TransactionDetailPanel
        key={openTxn.id}
        txn={openTxn}
        isAddingNew={isAddingNew}
        onChange={change}
        onSave={save}
        onDelete={remove}
        onClose={reset}
        onStatusChange={setStatus}
        onLocationChange={saveLocation}
        onPayerSaved={payerSaved}
      />,
    );
  }, [openTxn, isDetailOpen, isAddingNew, setSidePanelContent, change, save, remove, reset, setStatus, saveLocation, payerSaved]);

  return (
    <div className={`${styles.page} ${isPage ? styles.standalonePage : ''}`}>
      {isPage && <TransactionPageHeader isFiltered={isFiltered} filteredTotals={filteredTotals} />}
      <div className={styles.toolbar}>
        <TransactionHeader
          onTxnAdd={() => open.startAdding(transactions[0]?.balance ?? 0)}
          onBillAdd={() => setAddingBill(true)}
          searchTerm={searchTerm}
          onSearchChange={setSearchTerm}
          mobileFilter={mobileFilter}
          onMobileFilterChange={setMobileFilter}
          pendingApproval={{
            count: pendingApprovalCount,
            active: pendingOnly,
            onToggle: () => setFilters((current) => ({ ...current, pendingOnly: !current.pendingOnly })),
          }}
          filterToggle={{
            open: filtersOpen,
            active: isFiltered,
            onToggle: () => setFiltersOpen((isOpen) => !isOpen),
          }}
        />
        {filtersOpen && (
          <div className={styles.filterCard}>
            <TransactionFilterPanel
              filters={filters}
              onChange={setFilters}
              hideAccountFilter={!isPage}
              facets={facets}
            />
          </div>
        )}
        <ActiveFilterChips filters={filters} onChange={setFilters} hideAccounts={!isPage} />
      </div>
      <Bills
        accountId={accountId}
        budgetId={budgetId}
        adding={addingBill}
        onCloseAdding={() => setAddingBill(false)}
        onListChanged={reload}
      />
      {isLoading && transactions.length === 0 && <TransactionSkeleton />}
      {error && <div className={styles.errorBanner}>{error}</div>}
      {loading === LoadingState.SUCCESS && visible.length === 0 && (
        <p className={styles.emptyMessage}>
          {transactions.length === 0 && !isFiltered ? (
            <>
              No transactions yet. Bank alert emails show up here on their own once an AI provider is connected in{' '}
              <Link to="/settings?section=ai">Settings → AI</Link>; you can also add one by hand.
            </>
          ) : (
            'No transactions match this view.'
          )}
        </p>
      )}
      {(!isLoading || transactions.length > 0) && (
        <div className={styles.listWrapper}>
          {isMobile ? (
            <TransactionMobile
              transactions={visible}
              selectedTransactionId={openTxn?.id}
              showAccountName={isPage}
              categoryIds={categoryIds}
              onSelectTransaction={open.select}
            />
          ) : (
            <div className={styles.listArea}>
              <TransactionTable
                accountId={accountId}
                categoryIds={categoryIds}
                transactions={visible}
                open={open}
                saves={saves}
                selection={selection}
                isLoadingMore={isLoadingMore}
                onLoadMore={loadMore}
              />
              <BulkBar selection={selection} />
            </div>
          )}
        </div>
      )}
      {isMobile && nextCursor && (
        <button type="button" onClick={loadMore} disabled={isLoadingMore || isLoading}>
          {isLoadingMore ? 'Loading…' : 'Load more transactions'}
        </button>
      )}
    </div>
  );
}
