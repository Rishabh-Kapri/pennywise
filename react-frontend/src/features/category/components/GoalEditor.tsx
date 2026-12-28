import { useState } from 'react';
import type React from 'react';
import { Button, Input, Segmented, Select } from '@/components/common';
import { toast } from '@/utils';
import { draftFrom, type GoalDraft, goalFrom, type Schedule } from '../goals/goalDraft';
import { GOAL_TYPE_LABELS, WEEKDAYS } from '../goals/goalText';
import type { CategoryGoal, GoalType } from '../types/category.types';
import card from './GoalSection.module.css';
import styles from './GoalEditor.module.css';

const SCHEDULES: { id: Schedule; label: string }[] = [
  { id: 'weekly', label: 'Weekly' },
  { id: 'monthly', label: 'Monthly' },
  { id: 'yearly', label: 'Yearly' },
  { id: 'everyN', label: 'Every N months' },
  { id: 'once', label: 'Once' },
];

const TYPE_HINTS: Record<GoalType, string> = {
  NEED: 'For bills and spending that come due on a schedule.',
  TB: 'Build up and keep a balance, with no deadline.',
  TBD: 'Reach a balance by a month, spread evenly over the months left.',
  MF: 'Assign the same amount every month, whatever the balance.',
  DEBT: 'Put a fixed payment toward a debt every month.',
};

interface GoalEditorProps {
  initial: CategoryGoal | null;
  month: string;
  onCancel: () => void;
  onSave: (goal: CategoryGoal) => Promise<void>;
}

export function GoalEditor({ initial, month, onCancel, onSave }: GoalEditorProps) {
  const [draft, setDraft] = useState<GoalDraft>(() => draftFrom(initial, month));
  const [saving, setSaving] = useState(false);
  const update = (patch: Partial<GoalDraft>) => setDraft((d) => ({ ...d, ...patch }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const goal = goalFrom(draft, initial, month);
    if (typeof goal === 'string') {
      toast.error(goal);
      return;
    }
    setSaving(true);
    await onSave(goal);
    setSaving(false);
  };

  const isNeed = draft.type === 'NEED';
  const showRefill = isNeed && (draft.schedule === 'weekly' || draft.schedule === 'monthly');
  const showDay = isNeed && draft.schedule !== 'weekly';
  const needsMonth = draft.type === 'TBD' || (isNeed && ['yearly', 'everyN', 'once'].includes(draft.schedule));
  const amountLabel = (() => {
    if (draft.type === 'TB' || draft.type === 'TBD') return 'Balance to reach';
    if (draft.type === 'MF') return 'Assign each month';
    if (draft.type === 'DEBT') return 'Payment each month';
    return draft.schedule === 'weekly' ? 'I need each week' : 'I need';
  })();
  const monthLabel =
    draft.type === 'TBD' ? 'By' : draft.schedule === 'once' ? 'Due' : draft.schedule === 'yearly' ? 'Next due' : 'Starting';

  return (
    <form className={card.card} onSubmit={submit} aria-label={initial ? 'Edit target' : 'Create target'}>
      <div className={card.cardHeader}>
        <span className={card.label}>{initial ? 'Edit target' : 'New target'}</span>
      </div>

      <label className={styles.field}>
        <span className={styles.fieldLabel}>Type</span>
        <Select size="sm" value={draft.type} onChange={(e) => update({ type: e.target.value as GoalType })}>
          {(Object.keys(GOAL_TYPE_LABELS) as GoalType[]).map((type) => (
            <option key={type} value={type}>
              {GOAL_TYPE_LABELS[type]}
            </option>
          ))}
        </Select>
        <span className={card.subtle}>{TYPE_HINTS[draft.type]}</span>
      </label>

      {isNeed && (
        <Segmented
          label="Schedule"
          block
          value={draft.schedule}
          onChange={(schedule) => update({ schedule })}
          options={SCHEDULES.map(({ id, label }) => ({ value: id, label }))}
        />
      )}

      <div className={styles.fieldRow}>
        <label className={styles.field}>
          <span className={styles.fieldLabel}>{amountLabel}</span>
          <Input
            size="sm"
            type="number"
            inputMode="decimal"
            min="0"
            step="0.01"
            placeholder="0"
            value={draft.target}
            onChange={(e) => update({ target: e.target.value })}
            autoFocus
            required
          />
        </label>

        {isNeed && draft.schedule === 'everyN' && (
          <label className={styles.field}>
            <span className={styles.fieldLabel}>Every (months)</span>
            <Input
              size="sm"
              type="number"
              min="2"
              max="120"
              step="1"
              value={draft.every}
              onChange={(e) => update({ every: e.target.value })}
            />
          </label>
        )}

        {isNeed && draft.schedule === 'weekly' && (
          <label className={styles.field}>
            <span className={styles.fieldLabel}>Every</span>
            <Select size="sm" value={draft.weekday} onChange={(e) => update({ weekday: e.target.value })}>
              {WEEKDAYS.map((name, index) => (
                <option key={name} value={index}>
                  {name}
                </option>
              ))}
            </Select>
          </label>
        )}
      </div>

      {(needsMonth || showDay) && (
        <div className={styles.fieldRow}>
          {needsMonth && (
            <label className={styles.field}>
              <span className={styles.fieldLabel}>{monthLabel}</span>
              <Input
                size="sm"
                type="month"
                value={draft.targetMonth}
                onChange={(e) => update({ targetMonth: e.target.value })}
                required
              />
            </label>
          )}
          {showDay && (
            <label className={styles.field}>
              <span className={styles.fieldLabel}>By day</span>
              <Select size="sm" value={draft.day} onChange={(e) => update({ day: e.target.value })}>
                <option value="">Last day of month</option>
                {Array.from({ length: 31 }, (_, i) => i + 1).map((day) => (
                  <option key={day} value={day}>
                    {day}
                  </option>
                ))}
              </Select>
            </label>
          )}
        </div>
      )}

      {showRefill && (
        <fieldset className={styles.radioGroup}>
          <legend className={styles.fieldLabel}>Next month I want to</legend>
          <label className={styles.radio}>
            <input
              type="radio"
              name="refill"
              checked={!draft.needsWholeAmount}
              onChange={() => update({ needsWholeAmount: false })}
            />
            <span>
              Set aside another
              <small>Assign the full amount again, keeping what is left over</small>
            </span>
          </label>
          <label className={styles.radio}>
            <input
              type="radio"
              name="refill"
              checked={draft.needsWholeAmount}
              onChange={() => update({ needsWholeAmount: true })}
            />
            <span>
              Refill up to
              <small>Count what is left over and only top up the difference</small>
            </span>
          </label>
        </fieldset>
      )}

      <div className={card.actions}>
        <Button variant="primary" type="submit" disabled={saving}>
          {saving ? 'Saving…' : 'Save target'}
        </Button>
        <Button variant="ghost" size="sm" onClick={onCancel} disabled={saving}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
