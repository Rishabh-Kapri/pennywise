import type { LoadingState } from '../../utils/constants';

export interface Category {
  id?: string;
  budgetId: string;
  categoryGroupId: string;
  name: string;
  deleted?: boolean;
  createdAt?: string;
  updatedAt?: string;
  hidden?: boolean;
  note?: string | null;
  /** what belongs in the category; the classifier reads it too. May be empty. */
  description?: string | null;
  budgeted: Record<string, number>;
  activity?: Record<string, number>;
  balance?: Record<string, number>;
}

export interface CategoryGroup {
  id?: string;
  name: string;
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
  inflowAmount: number;
  loading: LoadingState;
  inflowLoading: LoadingState;
  /** `inflowAmount` is a real figure; stays true while it reloads. */
  inflowLoaded: boolean;
  error: string | null;
}
