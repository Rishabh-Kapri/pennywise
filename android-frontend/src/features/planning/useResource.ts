import { useCallback } from 'react';
import { useAppSelector } from '../../app/hooks';
import { apiClient } from '../../utils/api';
import { errorText } from '../../utils/errors';
import { useLoaded } from '../../utils/useLoaded';

/** One API answer, kept until the path or the budget changes, and the writes that change it. */
export function useResource<T>(path: string) {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const key = `${budgetId}:${path}`;
  const load = useCallback(async () => ({ key, answer: await apiClient.get<T>(path) }), [key, path]);
  const { data, ...rest } = useLoaded(budgetId ? load : null, (err) => errorText(err, 'Could not load this.'));

  return { ...rest, data: data?.key === key ? data.answer : undefined };
}
