import { type KeyboardEvent, useEffect, useMemo, useRef } from 'react';
import { GitMerge, Sparkle } from '@phosphor-icons/react';
import { useIsOrdinaryPayee } from '../hooks/useIsOrdinaryPayee';
import type { Payee, PayeeRule, PayeeStats } from '../types/payee.types';
import type { DuplicateGroup } from '../payeeUtils';
import {
  countByFilter,
  duplicateRows,
  type PayeeFilter,
  type PayeeListRow,
  type PayeeSort,
  payeeRows,
} from '../payeeRows';
import { PayeeBulkBar } from './PayeeBulkBar';
import { PayeeRow } from './PayeeRow';
import { Button, Chip, ChipGroup, Select } from '@/components/common';
import parts from './PayeeParts.module.css';
import row from './PayeeRow.module.css';
import styles from './PayeeList.module.css';

const FILTERS: { id: PayeeFilter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'rules', label: 'With rules' },
  { id: 'norules', label: 'No rules' },
  { id: 'unused', label: 'Unused' },
  { id: 'duplicates', label: 'Duplicates' },
  { id: 'transfers', label: 'Transfers' },
];

interface PayeeListProps {
  payees: Payee[];
  statsById: Record<string, PayeeStats>;
  rulesByPayee: Record<string, PayeeRule[]>;
  duplicateGroups: DuplicateGroup[];
  search: string;
  filter: PayeeFilter;
  sort: PayeeSort;
  selectedId: string;
  checkedIds: string[];
  loading: boolean;
  onFilterChange: (filter: PayeeFilter) => void;
  onSortChange: (sort: PayeeSort) => void;
  onSelect: (id: string) => void;
  onCheckedChange: (ids: string[]) => void;
  onMerge: (ids: string[], suggestedTargetId?: string) => void;
  onDelete: (ids: string[]) => void;
}

export function PayeeList({
  payees,
  statsById,
  rulesByPayee,
  duplicateGroups,
  search,
  filter,
  sort,
  selectedId,
  checkedIds,
  loading,
  onFilterChange,
  onSortChange,
  onSelect,
  onCheckedChange,
  onMerge,
  onDelete,
}: PayeeListProps) {
  const isOrdinary = useIsOrdinaryPayee();
  const listRef = useRef<HTMLDivElement | null>(null);
  const query = search.trim().toLowerCase();

  const counts = useMemo(
    () => countByFilter(payees, statsById, duplicateGroups),
    [payees, statsById, duplicateGroups],
  );
  const rows = useMemo(
    () => payeeRows(payees, statsById, rulesByPayee, filter, sort, query),
    [payees, statsById, rulesByPayee, filter, sort, query],
  );
  const visibleGroups = useMemo(
    () => (filter === 'duplicates' ? duplicateRows(duplicateGroups, rulesByPayee, query) : []),
    [filter, duplicateGroups, rulesByPayee, query],
  );
  const flatRows = filter === 'duplicates' ? visibleGroups.flatMap((group) => group.rows) : rows;
  const checkable = flatRows.filter(({ payee }) => isOrdinary(payee)).map(({ payee }) => payee.id!);
  const allChecked = checkable.length > 0 && checkable.every((id) => checkedIds.includes(id));

  useEffect(() => {
    listRef.current?.querySelector('[data-selected="true"]')?.scrollIntoView({ block: 'nearest' });
  }, [selectedId]);

  const toggle = (id: string) =>
    onCheckedChange(checkedIds.includes(id) ? checkedIds.filter((other) => other !== id) : [...checkedIds, id]);

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
    if ((event.target as HTMLElement).tagName === 'INPUT') return;
    event.preventDefault();
    const index = flatRows.findIndex(({ payee }) => payee.id === selectedId);
    const next = flatRows[Math.min(Math.max(index + (event.key === 'ArrowDown' ? 1 : -1), 0), flatRows.length - 1)];
    if (next) onSelect(next.payee.id!);
  };

  const renderRow = (item: PayeeListRow) => {
    const id = item.payee.id!;
    return (
      <PayeeRow
        key={id}
        row={item}
        stats={statsById[id]}
        query={query}
        selected={id === selectedId}
        checkable={isOrdinary(item.payee)}
        checked={checkedIds.includes(id)}
        anyChecked={checkedIds.length > 0}
        onSelect={() => onSelect(id)}
        onToggle={() => toggle(id)}
      />
    );
  };

  return (
    <div className={`${parts.card} ${styles.panel}`}>
      <div className={styles.toolbar}>
        <ChipGroup role="tablist" aria-label="Filter payees">
          {FILTERS.filter((item) => item.id === 'all' || item.id === filter || counts[item.id] > 0).map((item) => (
            <Chip
              key={item.id}
              role="tab"
              aria-selected={filter === item.id}
              active={filter === item.id}
              tone={item.id === 'duplicates' ? 'warning' : 'neutral'}
              count={counts[item.id]}
              onClick={() => onFilterChange(item.id)}
            >
              {item.id === 'duplicates' && <Sparkle size={12} weight="fill" />}
              {item.label}
            </Chip>
          ))}
        </ChipGroup>
        <div className={styles.headerRow}>
          {filter !== 'transfers' && checkable.length > 0 ? (
            <label className={styles.selectAll}>
              <input
                type="checkbox"
                className={`${row.checkbox} ${row.checkboxVisible}`}
                checked={allChecked}
                onChange={() =>
                  onCheckedChange(
                    allChecked
                      ? checkedIds.filter((id) => !checkable.includes(id))
                      : [...new Set([...checkedIds, ...checkable])],
                  )
                }
              />
              <span>{flatRows.length} shown</span>
            </label>
          ) : (
            <span className={styles.selectAll}>{flatRows.length} shown</span>
          )}
          {filter !== 'duplicates' && (
            <Select
              size="sm"
              value={sort}
              aria-label="Sort payees"
              onChange={(event) => onSortChange(event.target.value as PayeeSort)}>
              <option value="name">Name</option>
              <option value="used">Most used</option>
              <option value="recent">Recently used</option>
              <option value="spend">Most spent</option>
            </Select>
          )}
        </div>
      </div>

      <div className={styles.list} ref={listRef} role="listbox" tabIndex={0} onKeyDown={handleKeyDown}>
        {loading && payees.length === 0 &&
          Array.from({ length: 8 }, (_, index) => <div key={index} className={parts.rowSkeleton} />)}

        {filter === 'duplicates'
          ? visibleGroups.map((group) => (
              <div key={group.key} className={styles.group}>
                <div className={styles.groupHeader}>
                  <span>
                    {group.payees.length} payees look like <strong>{group.payees[0].name}</strong>
                  </span>
                  <Button
                    variant="soft"
                    size="sm"
                    onClick={() =>
                      onMerge(
                        group.payees.map((payee) => payee.id!),
                        group.suggestedTargetId,
                      )
                    }
                  >
                    <GitMerge size={14} /> Review merge
                  </Button>
                </div>
                {group.rows.map(renderRow)}
              </div>
            ))
          : rows.map(renderRow)}

        {!loading && flatRows.length === 0 && (
          <div className={parts.listEmpty}>
            {query
              ? `Nothing matches “${search.trim()}”.`
              : filter === 'duplicates'
                ? 'No likely duplicates. Nice and tidy.'
                : 'No payees here.'}
          </div>
        )}
      </div>

      {checkedIds.length > 0 && (
        <PayeeBulkBar
          count={checkedIds.length}
          onMerge={() => onMerge(checkedIds)}
          onDelete={() => onDelete(checkedIds)}
          onClear={() => onCheckedChange([])}
        />
      )}
    </div>
  );
}
