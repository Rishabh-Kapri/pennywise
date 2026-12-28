import { useCallback, useMemo, useState } from 'react';
import { VirtualList } from '@/components/common/VirtualList/VirtualList';
import type { BulkSelection } from '../../hooks/useBulkSelection';
import type { OpenTransaction } from '../../hooks/useOpenTransaction';
import type { TransactionSaves } from '../../hooks/useTransactionSaves';
import type { MonthGroupStats, Transaction } from '../../types/transaction.types';
import { getStickyHeaderForStartIndex, getTransactionRowHeight, groupTransactions } from '../../utils/transactionRows';
import { allAccountColumns, oneAccountColumns } from '../TransactionColumns/TransactionColumns';
import { SelectBox } from '../TransactionRow/SelectBox';
import { TransactionRow } from '../TransactionRow/TransactionRow';
import { MonthHeader } from './MonthHeader';
import styles from './TransactionTable.module.css';

interface Props {
  accountId: string;
  /** The category filter: a split payment shows its share of these. */
  categoryIds: string[];
  transactions: Transaction[];
  open: OpenTransaction;
  saves: TransactionSaves;
  selection: BulkSelection;
  isLoadingMore: boolean;
  onLoadMore: () => void;
}

export function TransactionTable({
  accountId,
  categoryIds,
  transactions,
  open,
  saves,
  selection,
  isLoadingMore,
  onLoadMore,
}: Props) {
  const [stickyHeader, setStickyHeader] = useState<{ label: string; stats: MonthGroupStats } | null>(null);
  const listItems = useMemo(() => groupTransactions(transactions, categoryIds), [transactions, categoryIds]);
  const cols = useMemo(
    () => (accountId ? oneAccountColumns(categoryIds) : allAccountColumns(categoryIds)),
    [accountId, categoryIds],
  );

  const { txn: selectedTxn, inlineEditingId, isAddingNew, select, editInline } = open;
  const { saveInput, autoSave } = saves;
  const { tickedIds, toggle } = selection;
  const rowProps = useMemo(
    () => ({
      listItems,
      cols,
      isAddingNew,
      selectedTxn,
      inlineEditingId,
      tickedIds,
      onSelect: select,
      onEditInline: editInline,
      onInputBlur: saveInput,
      onAutoSave: autoSave,
      onToggleTicked: toggle,
    }),
    [
      listItems,
      cols,
      isAddingNew,
      selectedTxn,
      inlineEditingId,
      tickedIds,
      select,
      editInline,
      saveInput,
      autoSave,
      toggle,
    ],
  );

  const rowHeight = useCallback((index: number) => getTransactionRowHeight(listItems[index]), [listItems]);

  const handleRowsRendered = useCallback(
    ({ startIndex, stopIndex }: { startIndex: number; stopIndex: number }) => {
      setStickyHeader(getStickyHeaderForStartIndex(listItems, startIndex));
      if (stopIndex >= listItems.length - 3) onLoadMore();
    },
    [listItems, onLoadMore],
  );

  return (
    <>
      <div className={styles.columnHeader}>
        <SelectBox
          aria-label="Select all loaded transactions"
          checked={selection.allTicked}
          indeterminate={selection.ids.length > 0 && !selection.allTicked}
          disabled={!selection.hasRows}
          onChange={selection.toggleAll}
        />
        {cols.map((col) => (
          <div key={col.key} style={{ ...col.layout }}>
            {col.label}
          </div>
        ))}
      </div>
      <div className={`${styles.body} ${isLoadingMore ? styles.loadingMore : ''}`}>
        {stickyHeader && <MonthHeader {...stickyHeader} sticky />}
        <VirtualList
          className={styles.virtualList}
          rowCount={listItems.length}
          rowHeight={rowHeight}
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
    </>
  );
}
