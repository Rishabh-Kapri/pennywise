import { spendingProgress } from '../spendingProgress';
import { ArrowsClockwise, CircleNotch, Sparkle, X } from '@phosphor-icons/react';
import type { Category } from '../types/category.types';
import { Button, IconButton } from '@/components/common';
import styles from './CategoryInfo.module.css';
import { ActivityPopover } from './ActivityModal';
import { AmountCell } from './AmountCell';
import type React from 'react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { toast } from '@/utils';
import { suggestCategoryDescription, updateCategoryDetails } from '../store/categorySlice';
import { selectSelectedBudget, selectSelectedMonth } from '@/features/budget/store/budgetSlice';
import { getLocaleDate, getPreviousMonthKey } from '@/utils/date.utils';
import { useAssignedEditor } from '../hooks/useAssignedEditor';
import { formatBudgetAmount } from '@/utils/format';
import { GoalSection } from './GoalSection';
import { CategoryActions } from './CategoryActions';
import { ALMOST_SPENT_SHARE } from '../spending';

interface CategoryInfoProps {
  category: Category;
  groupName?: string;
  onClose: () => void;
}

function statusOf(available: number, fraction: number) {
  if (available < 0) return { label: 'Overspent', className: styles.statusOver };
  if (available === 0 && fraction > 0) return { label: 'Fully spent', className: styles.statusIdle };
  if (fraction >= ALMOST_SPENT_SHARE) return { label: 'Almost spent', className: styles.statusWarn };
  if (available > 0) return { label: 'On track', className: styles.statusOk };
  return { label: 'Not funded', className: styles.statusIdle };
}

function toneClass(value: number) {
  if (value > 0) return styles.positive;
  if (value < 0) return styles.negative;
  return '';
}

// CategoryInfo is keyed by category id. Only typing creates a draft, so an
// untouched textarea follows group reloads without writing the old note back.
function useCategoryNote({ id, budgetId, note }: Category) {
  const dispatch = useAppDispatch();
  const [draft, setDraft] = useState<string | null>(null);
  const dirty = useRef<string | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const saving = useRef<Promise<void> | null>(null);

  const flush = useCallback(() => {
    window.clearTimeout(timer.current);
    if (!id || dirty.current === null) return;
    const value = dirty.current;
    dirty.current = null;
    // Closing can also be a budget switch. Never send the previous budget's
    // text with the new budget's credentials, even after waiting for a save.
    const save = async () => {
      if (!dispatch((_, getState) => selectSelectedBudget(getState())?.id === budgetId)) return;
      try {
        await dispatch(updateCategoryDetails({ categoryId: id, note: value })).unwrap();
        if (dirty.current === null && saving.current === request) setDraft(null);
      } catch {
        if (dirty.current === null && saving.current === request) dirty.current = value;
        toast.error("Couldn't save note", { description: 'Please try again.' });
      }
    };
    const request = (saving.current ?? Promise.resolve()).then(save);
    saving.current = request;
    void request.then(() => {
      if (saving.current === request) saving.current = null;
    });
  }, [id, budgetId, dispatch]);

  useEffect(() => flush, [flush]);

  const change = (value: string) => {
    window.clearTimeout(timer.current);
    dirty.current = !saving.current && value.trim() === (note ?? '').trim() ? null : value;
    setDraft(dirty.current);
    if (dirty.current !== null) timer.current = window.setTimeout(flush, 700);
  };
  return { value: draft ?? note ?? '', change, flush };
}

export function CategoryInfo({ category, groupName, onClose }: CategoryInfoProps) {
  const month = useAppSelector(selectSelectedMonth);
  const previousMonth = getPreviousMonthKey(month);
  const note = useCategoryNote(category);
  const [showActivity, setShowActivity] = useState(false);
  const activityRef = useRef<HTMLButtonElement | null>(null);
  const editor = useAssignedEditor(category, month);
  const dispatch = useAppDispatch();
  const categoryId = category.id ?? '';

  const [description, setDescription] = useState<string>(category.description ?? '');
  const [suggestion, setSuggestion] = useState<string | null>(null);
  const [suggesting, setSuggesting] = useState(false);

  const saveDescription = (next: string) => {
    if (!categoryId || next.trim() === (category.description ?? '').trim()) return;
    dispatch(updateCategoryDetails({ categoryId, description: next }))
      .unwrap()
      .catch(() => toast.error("Couldn't save description", { description: 'Please try again.' }));
  };

  const suggestDescription = async () => {
    if (!categoryId || suggesting) return;
    setSuggesting(true);
    try {
      setSuggestion(await suggestCategoryDescription(categoryId));
    } catch {
      toast.error("Couldn't get a suggestion right now");
    } finally {
      setSuggesting(false);
    }
  };

  const acceptSuggestion = () => {
    if (!suggestion) return;
    setDescription(suggestion);
    saveDescription(suggestion);
    setSuggestion(null);
  };

  const available = category.balance?.[month] ?? 0;
  const leftOver = category.balance?.[previousMonth] ?? 0;
  const assigned = editor.assigned;
  const activity = category.activity?.[month] ?? 0;
  const spent = Math.max(-activity, 0);
  const { funds, fraction, percent } = spendingProgress(spent, available);

  const status = statusOf(available, fraction);
  const monthName = getLocaleDate(month, { month: 'long' });

  return (
    <aside className={styles.inspector} aria-label={`${category.name} details`}>
      <header className={styles.header}>
        <div className={styles.heading}>
          {groupName && <span className={styles.eyebrow}>{groupName}</span>}
          <h2 className={styles.title}>{category.name}</h2>
        </div>
        <div className={styles.headerActions}>
          <CategoryActions category={category} />
          <IconButton label="Close" size="sm" icon={<X size={18} />} onClick={onClose} />
        </div>
      </header>

      <section className={styles.hero}>
        <div className={styles.heroTop}>
          <span className={styles.label}>Available in {monthName}</span>
          <span className={`${styles.status} ${status.className}`}>{status.label}</span>
        </div>
        <strong className={`${styles.heroAmount} ${toneClass(available)}`}>
          {formatBudgetAmount(available)}
        </strong>
        {(funds > 0 || spent > 0) && (
          <div className={styles.progress}>
            <div className={styles.meter} aria-hidden="true">
              <div
                className={`${styles.meterFill} ${available < 0 ? styles.meterOver : ''}`}
                style={{ width: `${percent}%` }}
              />
            </div>
            <span className={styles.progressText}>
              {formatBudgetAmount(spent)} spent{funds > 0 && ` of ${formatBudgetAmount(funds)}`}
            </span>
          </div>
        )}
        {available < 0 && (
          <Button variant="primary" className={styles.coverButton} onClick={() => editor.save(assigned - available)}>
            <ArrowsClockwise size={16} weight="bold" />
            Cover overspending · assign {formatBudgetAmount(-available)}
          </Button>
        )}
      </section>

      <dl className={styles.tiles}>
        <div className={styles.tile}>
          <dt>Assigned</dt>
          <dd>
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
                className={styles.tileButton}
                aria-label={`Edit amount assigned to ${category.name}`}
                onClick={editor.start}>
                {formatBudgetAmount(assigned)}
              </button>
            )}
          </dd>
        </div>
        <div className={styles.tile}>
          <dt>Activity</dt>
          <dd>
            <button
              ref={activityRef}
              type="button"
              className={styles.tileButton}
              aria-label={`Show ${category.name} activity`}
              onClick={() => setShowActivity(true)}>
              {formatBudgetAmount(activity)}
            </button>
          </dd>
        </div>
        <div className={`${styles.tile} ${styles.tileWide}`}>
          <dt>Left over from {getLocaleDate(previousMonth, { month: 'long' })}</dt>
          <dd className={toneClass(leftOver)}>{formatBudgetAmount(leftOver)}</dd>
        </div>
      </dl>

      <GoalSection category={category} month={month} assigned={assigned} onAssign={editor.save} />

      <section className={styles.notes}>
        <div className={styles.fieldHeader}>
          <label htmlFor={`category-description-${category.id}`} className={styles.label}>
            Description
          </label>
          <Button
            variant="soft"
            size="sm"
            className={styles.aiButton}
            onClick={suggestDescription}
            disabled={suggesting}
          >
            {suggesting ? (
              <CircleNotch size={14} weight="bold" className={styles.spin} />
            ) : (
              <Sparkle size={14} weight="fill" />
            )}
            {suggesting ? 'Thinking…' : description ? 'Rewrite with AI' : 'Suggest with AI'}
          </Button>
        </div>

        {suggestion && (
          <div className={styles.suggestion} aria-live="polite">
            <span className={styles.suggestionLabel}>
              <Sparkle size={12} weight="fill" /> Suggestion
            </span>
            <p className={styles.suggestionText}>{suggestion}</p>
            <div className={styles.suggestionActions}>
              <Button variant="primary" size="sm" onClick={acceptSuggestion}>
                Use this
              </Button>
              <Button variant="ghost" size="sm" onClick={suggestDescription} disabled={suggesting}>
                Try again
              </Button>
              <Button variant="ghost" size="sm" onClick={() => setSuggestion(null)}>
                Dismiss
              </Button>
            </div>
          </div>
        )}

        <textarea
          id={`category-description-${category.id}`}
          className={styles.notesInput}
          placeholder="What belongs in this category?"
          rows={2}
          maxLength={2000}
          value={description}
          onChange={(event: React.ChangeEvent<HTMLTextAreaElement>) => setDescription(event.target.value)}
          onBlur={() => saveDescription(description)}
        />
      </section>

      <section className={styles.notes}>
        <label htmlFor={`category-note-${category.id}`} className={styles.label}>
          Notes
        </label>
        <textarea
          id={`category-note-${category.id}`}
          className={styles.notesInput}
          placeholder="Add a note…"
          rows={3}
          maxLength={2000}
          value={note.value}
          onChange={(event) => note.change(event.target.value)}
          onBlur={note.flush}
        />
      </section>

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
    </aside>
  );
}
