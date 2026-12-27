import AsyncStorage from '@react-native-async-storage/async-storage';
import type { AuthTokens, User } from '../features/auth/types';
import type { Budget } from '../features/budget/types';

/**
 * Exported because background tasks (widgets, the location snap) read this key
 * directly -- they run without a Redux store, so `utils/headlessApi` goes
 * straight to storage rather than through `apiClient`.
 */
export const AUTH_STORAGE_KEY = 'pennywise_auth';

/**
 * The selected budget lives in Redux, which background tasks cannot see. It is
 * mirrored here so a headless request can send `x-budget-id` without the app
 * being open. Written by `budgetPersistenceMiddleware`.
 */
export const SELECTED_BUDGET_STORAGE_KEY = 'pennywise_selected_budget_id';

/** The budget list from the last launch, so the next one can load data without waiting for `GET /budgets`. */
export const BUDGETS_STORAGE_KEY = 'pennywise_budgets';

/** The figures the app last showed. Written and read by `app/lastVisit.ts`. */
const LAST_VISIT_STORAGE_KEY = 'pennywise_last_visit';

export interface LastVisit {
  shape: number;
  budgetId: string;
  month: string;
  slices: object;
}

export async function loadLastVisit(): Promise<LastVisit | null> {
  try {
    return JSON.parse((await AsyncStorage.getItem(LAST_VISIT_STORAGE_KEY)) ?? 'null') as LastVisit | null;
  } catch {
    return null;
  }
}

export async function saveLastVisit(visit: LastVisit): Promise<void> {
  await AsyncStorage.setItem(LAST_VISIT_STORAGE_KEY, JSON.stringify(visit));
}

export async function clearLastVisit(): Promise<void> {
  await AsyncStorage.removeItem(LAST_VISIT_STORAGE_KEY);
}

export async function loadAuthFromStorage(): Promise<{
  user: User | null;
  tokens: AuthTokens | null;
}> {
  try {
    const raw = await AsyncStorage.getItem(AUTH_STORAGE_KEY);
    if (!raw) return { user: null, tokens: null };
    const parsed = JSON.parse(raw) as { user?: User; tokens?: AuthTokens };
    if (!parsed.tokens?.refreshToken || !parsed.user) {
      await AsyncStorage.removeItem(AUTH_STORAGE_KEY);
      return { user: null, tokens: null };
    }
    return { user: parsed.user, tokens: parsed.tokens };
  } catch {
    return { user: null, tokens: null };
  }
}

export async function saveAuthToStorage(user: User, tokens: AuthTokens) {
  await AsyncStorage.setItem(AUTH_STORAGE_KEY, JSON.stringify({ user, tokens }));
}

const savedBudgetKeys = [SELECTED_BUDGET_STORAGE_KEY, BUDGETS_STORAGE_KEY, LAST_VISIT_STORAGE_KEY];
export const PENDING_PROMPTS_KEY = 'pennywise_pending_location_prompts';
export const LAST_BILL_ACCOUNT_KEY = 'pennywise_bill_account';

export async function clearSavedBudget() {
  await AsyncStorage.multiRemove(savedBudgetKeys);
}

export async function clearAuthFromStorage() {
  // Drop the budget alongside the session: a stale budget id outliving a logout
  // would leave background tasks querying the previous account's budget.
  await AsyncStorage.multiRemove([AUTH_STORAGE_KEY, ...savedBudgetKeys, PENDING_PROMPTS_KEY, LAST_BILL_ACCOUNT_KEY]);
}

/** Saves the list with `selectedId` marked as the selected budget. */
export async function saveBudgets(budgets: Budget[], selectedId: string): Promise<void> {
  const marked = budgets.map((budget) => ({ ...budget, isSelected: budget.id === selectedId }));
  await AsyncStorage.setItem(BUDGETS_STORAGE_KEY, JSON.stringify(marked));
}

export async function loadBudgets(): Promise<Budget[]> {
  try {
    const budgets: unknown = JSON.parse((await AsyncStorage.getItem(BUDGETS_STORAGE_KEY)) ?? '[]');
    return Array.isArray(budgets) ? (budgets as Budget[]) : [];
  } catch {
    return [];
  }
}

export async function saveSelectedBudgetId(budgetId: string): Promise<void> {
  await AsyncStorage.setItem(SELECTED_BUDGET_STORAGE_KEY, budgetId);
}

export async function loadSelectedBudgetId(): Promise<string | null> {
  try {
    return await AsyncStorage.getItem(SELECTED_BUDGET_STORAGE_KEY);
  } catch {
    return null;
  }
}
