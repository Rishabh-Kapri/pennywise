import type { LoadingState } from '../../utils/constants';
import type { BudgetRole } from '../sharing/types';

export interface Budget {
  id?: string;
  name: string;
  createdAt?: string;
  updatedAt?: string;
  isSelected?: boolean;
  /** The signed-in user's role in this budget. */
  role?: BudgetRole;
  metadata?: {
    inflowCategoryId: string;
    startingBalPayeeId: string;
    ccGroupId: string;
  };
}

export interface BudgetTemplateGroupInput {
  name: string;
  categories: { name: string }[];
}

export interface CreateBudgetPayload {
  name: string;
  templateGroups: BudgetTemplateGroupInput[];
}

export interface BudgetState {
  allBudgets: Budget[];
  selectedBudget: Budget | null;
  selectedMonth: string;
  /** The budgets came from the last launch and the server hasn't confirmed them yet. */
  isRestored: boolean;
  loading: LoadingState;
  error: string | null;
}
