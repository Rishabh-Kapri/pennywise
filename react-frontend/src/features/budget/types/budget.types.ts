import type { LoadingState } from '@/utils';
import type { BudgetOnboarding } from '@/features/onboarding/types';
import type { BudgetRole } from '@/features/sharing/types';

export interface Budget {
  id?: string;
  name: string;
  createdAt?: string;
  updatedAt?: string;
  isSelected?: boolean;
  /** The signed-in user's role in this budget. */
  role?: BudgetRole;
  /** How many people are in the budget, the user included. */
  memberCount?: number;
  metadata?: {
    inflowCategoryId: string;
    startingBalPayeeId: string;
    ccGroupId: string;
  };
  onboarding?: BudgetOnboarding;
}

export interface BudgetState {
  /** Changes each time a budget opens, even when returning to the same id. */
  visit: number;
  listRequestId?: string;
  allBudgets: Budget[];
  selectedBudget: Budget | null;
  selectedMonth: string;
  /** The budgets came from the last visit and the server hasn't confirmed them yet. */
  isRestored: boolean;
  loading: LoadingState;
  error: string | null;
}
