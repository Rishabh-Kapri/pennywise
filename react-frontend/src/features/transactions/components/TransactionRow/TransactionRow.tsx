import { type MouseEvent, useCallback, useEffect, useRef, useState } from 'react';
import type { VirtualRowProps } from '@/components/common/VirtualList/VirtualList';
import type { BulkSelection } from '../../hooks/useBulkSelection';
import { isSplit } from '../../split';
import type { ListItem, Transaction, TransactionColumns } from '../../types/transaction.types';
import { MonthHeader } from '../Transaction/MonthHeader';
import { InlineEditor } from './InlineEditor';
import { SelectBox } from './SelectBox';
import styles from './TransactionRow.module.css';

/** Clicks here don't end an inline edit: another cell, a tick box, or a dialog a picker opened. */
const KEEPS_EDITING = '[role="dialog"], [data-inline-edit-cell="true"], [data-bulk-select="true"]';

/** A click on an amount opens the details panel instead. */
const isInlineEditable = ({ key }: TransactionColumns) => key !== 'outflow' && key !== 'balance';

export interface Props {
  listItems: ListItem[];
  cols: TransactionColumns[];
  isAddingNew: boolean;
  selectedTxn: Transaction | null;
  inlineEditingId: string | null;
  /** Ticked rows. Separate from selectedTxn, which is the row open in the panel. */
  ticked: BulkSelection['ticked'];
  onSelect: (txn: Transaction) => void;
  onEditInline: (txn: Transaction | null) => void;
  onInputBlur: (key: keyof Transaction, value: string) => void;
  onAutoSave: (changes: Partial<Transaction>) => void;
  onToggleTicked: (id: string) => void;
}

export function TransactionRow({ index, style, listItems, ...rowProps }: Props & VirtualRowProps) {
  const item = listItems[index];

  if (item.type === 'header') {
    return (
      <div style={style}>
        <MonthHeader label={item.label} stats={item.stats} />
      </div>
    );
  }

  const isFirst = index === 0 || listItems[index - 1]?.type === 'header';
  const isLast = index === listItems.length - 1 || listItems[index + 1]?.type === 'header';
  const cardClass =
    isFirst && isLast ? styles.txnCardSingle : isFirst ? styles.txnCardFirst : isLast ? styles.txnCardLast : '';

  return (
    <div style={style}>
      <div className={`${styles.txnWrapper} ${cardClass} ${!isLast ? styles.txnDivider : ''}`}>
        <TransactionCells txn={item.txn} {...rowProps} />
      </div>
    </div>
  );
}

function TransactionCells({
  txn,
  cols,
  isAddingNew,
  selectedTxn,
  inlineEditingId,
  ticked,
  onSelect,
  onEditInline,
  onInputBlur,
  onAutoSave,
  onToggleTicked,
}: Omit<Props, 'listItems'> & { txn: Transaction }) {
  const [editingKey, setEditingKey] = useState<keyof Transaction | null>(null);
  const editorRef = useRef<HTMLDivElement | null>(null);
  const isEditing = inlineEditingId === txn.id;
  const isSelected = selectedTxn?.id === txn.id;
  const editedTxn = isEditing && isSelected ? selectedTxn : null;

  const stopEditing = useCallback(() => {
    setEditingKey(null);
    onEditInline(null);
  }, [onEditInline]);

  useEffect(() => {
    if (!isEditing || !editingKey || editingKey === 'note') return;

    const handleOutsideClick = (event: globalThis.MouseEvent) => {
      const target = event.target as Node;
      if (editorRef.current?.contains(target)) return;
      if (target instanceof Element && target.closest(KEEPS_EDITING)) return;
      stopEditing();
    };

    document.addEventListener('mousedown', handleOutsideClick);
    return () => document.removeEventListener('mousedown', handleOutsideClick);
  }, [editingKey, isEditing, stopEditing]);

  useEffect(() => {
    if (!isEditing) setEditingKey(null);
  }, [isEditing]);

  const startEditing = (key: keyof Transaction) => (event: MouseEvent<HTMLDivElement>) => {
    // one picker can't show a split, so the click opens the panel like the rest of the row
    if (key === 'categoryName' && isSplit(txn.categoryParts)) return;
    event.stopPropagation();
    if (isEditing && editingKey === key) return;
    setEditingKey(key);
    onEditInline(txn);
  };

  const pick = (changes: Partial<Transaction>) => {
    if (isAddingNew) return;
    onAutoSave(changes);
    stopEditing();
  };

  return (
    <div
      data-testid={`transaction-${txn.id}`}
      className={`${styles.txnRow} ${isSelected ? styles.txnRowSelected : ''}`}
      onClick={() => {
        if (!isSelected) onSelect(txn);
      }}>
      <SelectBox
        inRow
        aria-label={`Select ${txn.payeeName || 'transaction'}`}
        checked={ticked.has(txn.id as string)}
        onChange={() => onToggleTicked(txn.id as string)}
      />
      {cols.map((col) => {
        const isActive = editedTxn !== null && editingKey === col.key;
        const cell = isActive ? (
          <InlineEditor
            col={col}
            txn={editedTxn}
            onPick={pick}
            onBlur={(key, value) => {
              onInputBlur(key, value);
              stopEditing();
            }}
          />
        ) : col.render ? (
          col.render(txn)
        ) : (
          (txn[col.key] as string | null)
        );

        return (
          <div key={col.key} style={{ ...col.layout }} className={col.className}>
            {isInlineEditable(col) ? (
              <div
                data-inline-edit-cell="true"
                ref={isActive ? editorRef : null}
                className={`${styles.inlineEditHitArea} ${col.key === 'date' ? styles.dateInlineEditHitArea : ''} ${col.key === 'payeeName' || col.key === 'note' ? styles.inlineEditBox : ''} ${col.key === 'payeeName' ? styles.payeeInlineEdit : ''} ${isActive ? styles.inlineEditActive : ''}`}
                onClick={startEditing(col.key)}>
                {cell}
              </div>
            ) : (
              cell
            )}
          </div>
        );
      })}
    </div>
  );
}
