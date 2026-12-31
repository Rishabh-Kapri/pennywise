import { spendingProgress } from '../spendingProgress';
import { memo, useRef, useState } from 'react';
import type { Category } from '../types/category.types';
import styles from './CategoryItemList.module.css';
import { MovePopover } from './popovers/MovePopover';
import { AmountCell } from './AmountCell';
import { CategoryActions } from './CategoryActions';
import { ActivityPopover } from './ActivityModal';
import { useAssignedEditor } from '../hooks/useAssignedEditor';
import { formatBudgetAmount } from '@/utils/format';
import { getGoalProgress, type GoalProgress } from '../goals/goalProgress';
import { describeProgress } from '../goals/goalText';
import { ALMOST_SPENT_SHARE, spentIn } from '../spending';

interface Props {
  month: string;
  categories: Category[];
  selectedCategoryId?: string;
  onSelectCategory: (category: Category) => void;
  openPopoverId: string | null;
  onPopoverOpen: (id: string) => void;
  onPopoverClose: () => void;
}

interface CategoryItemProps extends Pick<Props, 'month' | 'onSelectCategory' | 'onPopoverOpen' | 'onPopoverClose'> {
  category: Category;
  isSelected: boolean;
  isPopoverOpen: boolean;
}

type MeterStatus = 'healthy' | 'warning' | 'danger';

function getMeterStatus(balance: number, percentUsed: number): MeterStatus {
  if (balance < 0) return 'danger';
  if (percentUsed >= ALMOST_SPENT_SHARE * 100) return 'warning';
  return 'healthy';
}

// A target's progress takes over the meter: how much of this month's need is
// funded, rather than how much of the available funds is spent.
const GOAL_STATUS: Record<GoalProgress['status'], MeterStatus | 'snoozed'> = {
  funded: 'healthy',
  underfunded: 'warning',
  overspent: 'danger',
  snoozed: 'snoozed',
};

const STATUS_CLASS: Record<MeterStatus | 'snoozed', string> = {
  healthy: styles.healthy,
  warning: styles.warning,
  danger: styles.danger,
  snoozed: styles.snoozed,
};

// Memoized: a reload, a selection or an edit then draws only the rows it changes.
const CategoryItem = memo(function CategoryItem({
  month,
  category,
  isSelected,
  onSelectCategory,
  isPopoverOpen,
  onPopoverOpen,
  onPopoverClose,
}: CategoryItemProps) {
  const availableRef = useRef<HTMLButtonElement | null>(null);
  const activityRef = useRef<HTMLButtonElement | null>(null);
  const [showActivity, setShowActivity] = useState(false);
  const editor = useAssignedEditor(category, month);

  const assigned = editor.assigned;
  const activity = category.activity?.[month] ?? 0;
  const balance = category.balance?.[month] ?? 0;
  const spent = spentIn(category, month);
  const { funds, percent } = spendingProgress(spent, balance);
  const goal = getGoalProgress(category, month);
  const showMeter = goal !== null || funds > 0 || spent > 0;
  const meterStatus = goal ? GOAL_STATUS[goal.status] : getMeterStatus(balance, percent);
  const meterPercent = goal ? goal.percent : percent;

  const pillClass = [
    styles.pill,
    balance < 0 && styles.pillOver,
    balance > 0 && styles.pillPositive,
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <div
      role="row"
      aria-selected={isSelected}
      onClick={() => onSelectCategory(category)}
      className={`${styles.row} ${isSelected ? styles.selected : ''}`}>
      <div className={styles.nameCell} role="cell">
        <div className={styles.nameLine}>
          <span className={styles.name}>{category.name}</span>
          <span className={styles.actions}>
            <CategoryActions category={category} />
          </span>
        </div>
        {showMeter && (
          <div className={styles.meterRow}>
            <div className={`${styles.meter} ${STATUS_CLASS[meterStatus]}`} aria-hidden="true">
              <div className={styles.meterFill} style={{ width: `${meterPercent}%` }} />
            </div>
            {goal && goal.status !== 'funded' && (
              <span className={`${styles.goalHint} ${STATUS_CLASS[meterStatus]}`}>{describeProgress(goal)}</span>
            )}
          </div>
        )}
        <span className={styles.mobileMeta}>
          {formatBudgetAmount(spent)} spent{funds > 0 && ` of ${formatBudgetAmount(funds)}`}
        </span>
      </div>

      <div className={`${styles.cell} ${styles.assignedCell}`} role="cell">
        {editor.isEditing ? (
          <AmountCell
            value={editor.draft}
            isEditing
            onChange={editor.onChange}
            onBlur={editor.commit}
            onKeyDown={editor.onKeyDown}
          />
        ) : (
          <button
            type="button"
            className={styles.cellButton}
            aria-label={`Edit amount assigned to ${category.name}`}
            onClick={(e) => {
              e.stopPropagation();
              editor.start();
            }}>
            <AmountCell value={assigned} />
          </button>
        )}
      </div>

      <div className={`${styles.cell} ${styles.activityCell}`} role="cell">
        <button
          ref={activityRef}
          type="button"
          className={styles.cellButton}
          aria-label={`Show ${category.name} transactions`}
          onClick={(e) => {
            e.stopPropagation();
            setShowActivity(true);
          }}>
          <AmountCell value={activity} />
        </button>
        {showActivity && (
          <ActivityPopover
            onClose={() => setShowActivity(false)}
            triggerRef={activityRef}
            categoryId={category.id ?? ''}
            categoryName={category.name}
            month={month}
            activityAmount={activity}
          />
        )}
      </div>

      <div className={styles.cell} role="cell">
        <button
          ref={availableRef}
          type="button"
          className={pillClass}
          aria-haspopup="dialog"
          aria-controls={`popover-content-${category.id}`}
          aria-label={`Move money from ${category.name}`}
          onClick={(e) => {
            e.stopPropagation();
            onPopoverOpen(category.id ?? '');
          }}>
          {formatBudgetAmount(balance)}
        </button>
        {isPopoverOpen && (
          <MovePopover
            triggerRef={availableRef}
            categoryId={category.id ?? ''}
            categoryName={category.name}
            amount={balance}
            onClose={onPopoverClose}
          />
        )}
      </div>
    </div>
  );
});

export default function CategoryItemList({ categories, selectedCategoryId, openPopoverId, ...rest }: Props) {
  if (!categories?.length) {
    return <div className={styles.empty}>No categories in this group yet.</div>;
  }

  return (
    <div role="rowgroup">
      {categories.map((category) => (
        <CategoryItem
          key={category.id}
          category={category}
          isSelected={selectedCategoryId === category.id}
          isPopoverOpen={openPopoverId === category.id}
          {...rest}
        />
      ))}
    </div>
  );
}
