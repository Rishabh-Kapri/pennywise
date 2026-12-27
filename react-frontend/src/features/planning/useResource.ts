import { useAppSelector } from '../../app/hooks';
import { useLoadAndSave } from '../../hooks/useLoadAndSave';
import { apiClient } from '../../utils/api';

/**
 * One API answer, kept until the path or the budget changes, and the writes
 * that change it. The last answer stays up while the next one loads.
 */
export function useResource<T>(path: string) {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const key = budgetId ? `${budgetId}:${path}` : '';
  const { data, loadedKey, ...resource } = useLoadAndSave(key, () => apiClient.get<T>(path));
  return { ...resource, data: loadedKey === key ? data : undefined };
}
