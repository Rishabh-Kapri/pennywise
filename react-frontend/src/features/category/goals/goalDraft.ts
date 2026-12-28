import type { CategoryGoal, GoalCadence, GoalType } from '../types/category.types';

/** The NEED schedules the editor offers; "every N months" is a monthly cadence. */
export type Schedule = 'weekly' | 'monthly' | 'yearly' | 'everyN' | 'once';

/** A target as text while it's edited. */
export interface GoalDraft {
  type: GoalType;
  schedule: Schedule;
  target: string;
  day: string; // '' = last day of month
  weekday: string;
  every: string;
  targetMonth: string;
  needsWholeAmount: boolean;
}

function scheduleOf(goal: CategoryGoal): Schedule {
  if (goal.cadence === 'weekly' || goal.cadence === 'yearly') return goal.cadence;
  if (goal.cadence === 'none') return 'once';
  return (goal.cadenceFrequency ?? 1) > 1 ? 'everyN' : 'monthly';
}

export function draftFrom(goal: CategoryGoal | null, month: string): GoalDraft {
  return {
    type: goal?.type ?? 'NEED',
    schedule: goal ? scheduleOf(goal) : 'monthly',
    target: goal ? String(goal.target) : '',
    day: goal?.cadence !== 'weekly' && goal?.day ? String(goal.day) : '',
    weekday: goal?.cadence === 'weekly' ? String(goal.day ?? 0) : '1',
    every: String(goal?.cadenceFrequency && goal.cadenceFrequency > 1 ? goal.cadenceFrequency : 3),
    targetMonth: goal?.targetMonth ?? month,
    needsWholeAmount: goal?.needsWholeAmount ?? true,
  };
}

const CADENCE: Record<Schedule, GoalCadence> = {
  weekly: 'weekly',
  monthly: 'monthly',
  yearly: 'yearly',
  everyN: 'monthly',
  once: 'none',
};

/** The target to save, or what's wrong with the form. */
export function goalFrom(draft: GoalDraft, base: CategoryGoal | null, month: string): CategoryGoal | string {
  const target = Number(draft.target);
  if (!Number.isFinite(target) || target <= 0) return 'Enter an amount greater than zero';

  const goal: CategoryGoal = {
    type: draft.type,
    target,
    needsWholeAmount: false,
    // a target applies from the month it was created in; edits keep that
    creationMonth: base?.creationMonth ?? month,
    snoozedMonth: base?.snoozedMonth,
  };
  if (draft.type === 'TBD') {
    if (!draft.targetMonth) return 'Pick the month to reach it by';
    goal.targetMonth = draft.targetMonth;
  }
  if (draft.type !== 'NEED') return goal;

  goal.cadence = CADENCE[draft.schedule];
  switch (draft.schedule) {
    case 'weekly':
      goal.day = Number(draft.weekday);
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
  if (draft.schedule !== 'weekly' && draft.day) goal.day = Number(draft.day);
  if (draft.schedule === 'yearly' || draft.schedule === 'everyN' || draft.schedule === 'once') {
    if (!draft.targetMonth) return 'Pick the month it is due';
    goal.targetMonth = draft.targetMonth;
  }
  return goal;
}
