import {
  ArrowDownIcon as ArrowDown,
  ArrowUpIcon as ArrowUp,
  CalendarDotsIcon as CalendarDays,
  FunnelSimpleIcon as Funnel,
  PlusIcon as Plus,
  ReceiptIcon as Receipt,
  MagnifyingGlassIcon as Search,
} from '@phosphor-icons/react';
import { Button } from '@/components/common';
import styles from './TransactionHeader.module.css';

export type MobileFilter = 'all' | 'incoming' | 'outgoing' | 'week';

export interface TransactionHeaderProps {
  onTxnAdd: () => void;
  onBillAdd: () => void;
  searchTerm: string;
  onSearchChange: (v: string) => void;
  mobileFilter: MobileFilter;
  onMobileFilterChange: (v: MobileFilter) => void;
  /** Renders a button that shows/hides a filter panel the host owns. */
  filterToggle: { open: boolean; active: boolean; onToggle: () => void };
  /** Shows only transactions waiting for approval. Hidden when there are none. */
  pendingApproval: { count: number; active: boolean; onToggle: () => void };
}

export function TransactionHeader({
  onTxnAdd,
  onBillAdd,
  searchTerm,
  onSearchChange,
  mobileFilter,
  onMobileFilterChange,
  filterToggle,
  pendingApproval,
}: TransactionHeaderProps) {
  return (
    <div className={styles.container}>
      <div className={styles.actionContainer}>
        <Button variant="primary" size="lg" className={styles.addButton} onClick={onTxnAdd}>
          <Plus size={16} weight="bold" />
          <span>Add Expense</span>
        </Button>
        <Button variant="secondary" size="lg" className={styles.billButton} onClick={onBillAdd}>
          <Receipt size={16} />
          <span>Upload bill</span>
        </Button>
        <div className={styles.trailingActions}>
          {(pendingApproval.count > 0 || pendingApproval.active) && (
            <Button
              variant="secondary"
              size="lg"
              className={styles.pendingToggle}
              aria-pressed={pendingApproval.active}
              onClick={pendingApproval.onToggle}>
              {pendingApproval.count} Pending Approval
            </Button>
          )}
          <Button
            variant="secondary"
            size="lg"
            aria-pressed={filterToggle.open}
            aria-expanded={filterToggle.open}
            onClick={filterToggle.onToggle}>
            <Funnel size={16} weight={filterToggle.active ? 'bold' : 'regular'} />
            <span>Filters</span>
            {filterToggle.active && <span className={styles.filterDot} aria-label="Filters active" />}
          </Button>
          <div className={styles.searchContainer}>
            <Search size={16} />
            <input
              type="search"
              aria-label="Search transactions"
              className={styles.searchInput}
              placeholder="Search transactions"
              value={searchTerm}
              onChange={(e) => onSearchChange(e.target.value)}
            />
          </div>
        </div>
      </div>
      <div className={styles.mobileFilterChips}>
        {(['incoming', 'outgoing', 'week'] as const).map((f) => {
          const Icon = f === 'incoming' ? ArrowDown : f === 'outgoing' ? ArrowUp : CalendarDays;
          const label = f === 'week' ? 'This week' : f.charAt(0).toUpperCase() + f.slice(1);
          const isSelected = mobileFilter === f;

          return (
            <button
              key={f}
              type="button"
              className={`${styles.filterChip} ${isSelected ? styles.activeFilterChip : ''}`}
              onClick={() => onMobileFilterChange(mobileFilter === f ? 'all' : f)}>
              <Icon size={16} weight={isSelected ? 'fill' : 'regular'} />
              <span>{label}</span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
