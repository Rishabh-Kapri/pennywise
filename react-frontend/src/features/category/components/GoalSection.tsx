import { useState } from 'react';
import { BellSimpleSlash, PencilSimple, Plus, Target, Trash } from '@phosphor-icons/react';
import { useAppDispatch } from '@/app/hooks';
import { attempt, toast } from '@/utils';
import type { Category, CategoryGoal } from '../types/category.types';
import { deleteCategoryGoal, updateCategoryGoal } from '../store/categorySlice';
import { getGoalProgress } from '../goals/goalProgress';
import { describeGoal, describeProgress, describeRefill, GOAL_TYPE_LABELS } from '../goals/goalText';
import { formatBudgetAmount } from '@/utils/format';
import { getLocaleDate } from '@/utils/date.utils';
import { Button } from '@/components/common';
import { GoalEditor } from './GoalEditor';
import styles from './GoalSection.module.css';

interface GoalSectionProps {
  category: Category;
  month: string;
  /** current assigned amount; "Assign" tops it up by the underfunded amount */
  assigned: number;
  onAssign: (budgeted: number) => void;
}

const STATUS_CLASS = {
  funded: styles.funded,
  underfunded: styles.underfunded,
  overspent: styles.overspent,
  snoozed: styles.snoozed,
} as const;

/** The category's target: what it asks for this month and the actions on it. */
export function GoalSection({ category, month, assigned, onAssign }: GoalSectionProps) {
  const dispatch = useAppDispatch();
  const [editing, setEditing] = useState(false);
  const goal = category.goal;
  const categoryId = category.id ?? '';

  if (editing) {
    return (
      <GoalEditor
        initial={goal ?? null}
        month={month}
        onCancel={() => setEditing(false)}
        onSave={async (next) => {
          await attempt("Couldn't save target", async () => {
            await dispatch(updateCategoryGoal({ categoryId, goal: next })).unwrap();
            setEditing(false);
            toast.success('Target saved');
          }, 'Please try again.');
        }}
      />
    );
  }

  if (!goal) {
    return (
      <section className={styles.empty}>
        <Target size={20} className={styles.emptyIcon} />
        <div className={styles.emptyText}>
          <strong>No target</strong>
          <span>Set how much this category needs and when, and see what to assign each month.</span>
        </div>
        <Button variant="soft" size="sm" onClick={() => setEditing(true)}>
          <Plus size={14} weight="bold" /> Create target
        </Button>
      </section>
    );
  }

  const progress = getGoalProgress(category, month);
  const refill = describeRefill(goal);
  const snoozed = goal.snoozedMonth === month;

  const save = (next: CategoryGoal, success: string) =>
    dispatch(updateCategoryGoal({ categoryId, goal: next }))
      .unwrap()
      .then(() => toast.success(success))
      .catch(() => toast.error("Couldn't update target", { description: 'Please try again.' }));

  const remove = () =>
    dispatch(deleteCategoryGoal(categoryId))
      .unwrap()
      .then(() => toast.success('Target removed'))
      .catch(() => toast.error("Couldn't remove target", { description: 'Please try again.' }));

  return (
    <section className={styles.card} aria-label="Target">
      <div className={styles.cardHeader}>
        <span className={styles.label}>Target</span>
        <span className={styles.typeChip}>{GOAL_TYPE_LABELS[goal.type]}</span>
      </div>
      <p className={styles.summary}>{describeGoal(goal)}</p>
      {refill && <p className={styles.subtle}>{refill}</p>}

      {progress ? (
        <div className={styles.progress}>
          <div className={`${styles.meter} ${STATUS_CLASS[progress.status]}`} aria-hidden="true">
            <div className={styles.meterFill} style={{ width: `${progress.percent}%` }} />
          </div>
          <div className={styles.progressRow}>
            <span className={styles.progressStatus}>{describeProgress(progress)}</span>
            {progress.needed > 0 && (
              <span className={styles.subtle}>
                {formatBudgetAmount(Math.max(progress.funded, 0))} of {formatBudgetAmount(progress.needed)}
              </span>
            )}
          </div>
          {progress.overall && (
            <span className={styles.subtle}>
              {formatBudgetAmount(Math.max(progress.overall.funded, 0))} of{' '}
              {formatBudgetAmount(progress.overall.target)} saved overall
            </span>
          )}
          {progress.dueMonth && (
            <span className={styles.subtle}>
              Due {getLocaleDate(progress.dueMonth, { month: 'short', year: 'numeric' })}
              {progress.monthsLeft && progress.monthsLeft > 1 ? ` · ${progress.monthsLeft} months left` : ''}
            </span>
          )}
        </div>
      ) : (
        <p className={styles.subtle}>
          {month < goal.creationMonth ? 'This target starts in a later month.' : 'Nothing due this month.'}
        </p>
      )}

      {progress && progress.underfunded > 0 && !snoozed && (
        <Button variant="primary" onClick={() => onAssign(assigned + progress.underfunded)}>
          Assign {formatBudgetAmount(progress.underfunded)}
        </Button>
      )}

      <div className={styles.actions}>
        <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
          <PencilSimple size={14} /> Edit
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() =>
            save(
              { ...goal, snoozedMonth: snoozed ? undefined : month },
              snoozed ? 'Target resumed' : 'Target snoozed for this month',
            )
          }>
          <BellSimpleSlash size={14} /> {snoozed ? 'Unsnooze' : 'Snooze'}
        </Button>
        <Button variant="dangerGhost" size="sm" onClick={remove}>
          <Trash size={14} /> Remove
        </Button>
      </div>
    </section>
  );
}
