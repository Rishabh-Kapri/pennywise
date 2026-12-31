import type { LoadingState } from '../../utils/constants';

/**
 * Target types (mirrors react-frontend's category.types.ts and model.CategoryGoal):
 * NEED needed for spending on a schedule, TB savings balance, TBD balance by a
 * month, MF monthly savings builder, DEBT monthly debt payment.
 */
export type GoalType = 'NEED' | 'TB' | 'TBD' | 'MF' | 'DEBT';

/** How often a NEED target repeats; `none` is once, by targetMonth. */
export type GoalCadence = 'none' | 'weekly' | 'monthly' | 'yearly';

export interface CategoryGoal {
  type: GoalType;
  target: number;
  cadence?: GoalCadence;
  /** every N months / years */
  cadenceFrequency?: number;
  /** weekday (0 = Sunday) for weekly, else day of month; absent = last day */
  day?: number;
  /** true: refill up to target; false: set aside another target */
  needsWholeAmount: boolean;
  /** YYYY-MM: TBD deadline, or first due month of a once/yearly/every-N target */
  targetMonth?: string;
  /** YYYY-MM: the first month the target applies to */
  creationMonth: string;
  /** YYYY-MM: the one month the target is snoozed for */
  snoozedMonth?: string;
}

export interface Category {
  id?: string;
  budgetId: string;
  categoryGroupId: string;
  name: string;
  deleted?: boolean;
  createdAt?: string;
  updatedAt?: string;
  hidden?: boolean;
  /** system categories (Inflow: Ready to Assign) can't be renamed, moved or hidden */
  isSystem?: boolean;
  note?: string | null;
  /** what belongs in the category; the classifier reads it too. May be empty. */
  description?: string | null;
  goal?: CategoryGoal | null;
  budgeted: Record<string, number>;
  activity?: Record<string, number>;
  balance?: Record<string, number>;
  /** Money that came straight in by month, for categories with a savings target. */
  received?: Record<string, number>;
}

export interface CategoryGroup {
  id?: string;
  name: string;
  hidden?: boolean;
  collapsed: boolean;
  balance: Record<string, number>;
  budgeted: Record<string, number>;
  activity: Record<string, number>;
  categories: Category[];
  isSystem: boolean;
}

export interface CategoryState {
  allCategories: Category[];
  allCategoryGroups: CategoryGroup[];
  groupsMonth?: string;
  groupsRequestId?: string;
  inflowAmount: number;
  loading: LoadingState;
  inflowLoading: LoadingState;
  /** `inflowAmount` is a real figure; stays true while it reloads. */
  inflowLoaded: boolean;
  error: string | null;
}
