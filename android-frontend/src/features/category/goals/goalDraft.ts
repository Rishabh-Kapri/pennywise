// The web's GoalEditor form state (react-frontend …/components/GoalSection.tsx), as plain functions.
import type { CategoryGoal, GoalCadence, GoalType } from '../types';

/** The NEED schedules the editor offers; "every N months" is a monthly cadence. */
export type Schedule = 'weekly' | 'monthly' | 'yearly' | 'everyN' | 'once';

export const SCHEDULES: { value: Schedule; label: string }[] = [
  { value: 'weekly', label: 'Weekly' },
  { value: 'monthly', label: 'Monthly' },
  { value: 'yearly', label: 'Yearly' },
  { value: 'everyN', label: 'Every N months' },
  { value: 'once', label: 'Once' }
];

export interface GoalDraft {
  type: GoalType;
  schedule: Schedule;
  target: number;
  /** day of month; 0 = last day */
  day: number;
  /** 0 = Sunday */
  weekday: number;
  every: string;
  /** YYYY-MM */
  targetMonth: string;
  needsWholeAmount: boolean;
}

function scheduleOf(goal: CategoryGoal): Schedule {
  if (goal.cadence === 'weekly' || goal.cadence === 'yearly') return goal.cadence;
  if (goal.cadence === 'none') return 'once';
  return (goal.cadenceFrequency ?? 1) > 1 ? 'everyN' : 'monthly';
}

export function draftFrom(goal: CategoryGoal | null | undefined, month: string): GoalDraft {
  return {
    type: goal?.type ?? 'NEED',
    schedule: goal ? scheduleOf(goal) : 'monthly',
    target: goal?.target ?? 0,
    day: goal?.cadence !== 'weekly' && goal?.day ? goal.day : 0,
    weekday: goal?.cadence === 'weekly' ? (goal.day ?? 0) : 1,
    every: String(goal?.cadenceFrequency && goal.cadenceFrequency > 1 ? goal.cadenceFrequency : 3),
    targetMonth: goal?.targetMonth ?? month,
    needsWholeAmount: goal?.needsWholeAmount ?? true
  };
}

const CADENCE: Record<Schedule, GoalCadence> = {
  weekly: 'weekly',
  monthly: 'monthly',
  yearly: 'yearly',
  everyN: 'monthly',
  once: 'none'
};

/** Which fields the editor shows for a draft. */
export function draftFields(draft: GoalDraft) {
  const isNeed = draft.type === 'NEED';
  return {
    isNeed,
    showRefill: isNeed && (draft.schedule === 'weekly' || draft.schedule === 'monthly'),
    showDay: isNeed && draft.schedule !== 'weekly',
    showWeekday: isNeed && draft.schedule === 'weekly',
    showEvery: isNeed && draft.schedule === 'everyN',
    needsMonth: draft.type === 'TBD' || (isNeed && ['yearly', 'everyN', 'once'].includes(draft.schedule)),
    amountLabel:
      draft.type === 'TB' || draft.type === 'TBD'
        ? 'Balance to reach'
        : draft.type === 'MF'
          ? 'Assign each month'
          : draft.type === 'DEBT'
            ? 'Payment each month'
            : draft.schedule === 'weekly'
              ? 'I need each week'
              : 'I need',
    monthLabel: draft.type === 'TBD' ? 'By' : draft.schedule === 'once' ? 'Due' : draft.schedule === 'yearly' ? 'Next due' : 'Starting'
  };
}

/** The goal to save, or why it can't be. */
export function goalFrom(draft: GoalDraft, base: CategoryGoal | null | undefined, month: string): CategoryGoal | string {
  const target = draft.target;
  if (!Number.isFinite(target) || target <= 0) return 'Enter an amount greater than zero';

  const goal: CategoryGoal = {
    type: draft.type,
    target,
    needsWholeAmount: false,
    // a target applies from the month it was created in; edits keep that
    creationMonth: base?.creationMonth ?? month,
    snoozedMonth: base?.snoozedMonth
  };
  if (draft.type === 'TBD') {
    if (!draft.targetMonth) return 'Pick the month to reach it by';
    goal.targetMonth = draft.targetMonth;
  }
  if (draft.type !== 'NEED') return goal;

  goal.cadence = CADENCE[draft.schedule];
  switch (draft.schedule) {
    case 'weekly':
      goal.day = draft.weekday;
      goal.needsWholeAmount = draft.needsWholeAmount;
      break;
    case 'monthly':
      goal.needsWholeAmount = draft.needsWholeAmount;
      break;
    case 'everyN': {
      const every = Number(draft.every);
      if (!Number.isInteger(every) || every < 2 || every > 120) return 'Repeat every 2 to 120 months';
      goal.cadenceFrequency = every;
      break;
    }
  }
  if (draft.schedule !== 'weekly' && draft.day) goal.day = draft.day;
  if (draft.schedule === 'yearly' || draft.schedule === 'everyN' || draft.schedule === 'once') {
    if (!draft.targetMonth) return 'Pick the month it is due';
    goal.targetMonth = draft.targetMonth;
  }
  return goal;
}
