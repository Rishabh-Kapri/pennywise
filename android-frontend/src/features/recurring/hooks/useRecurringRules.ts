import { useEffect, useMemo, useState } from 'react';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { todayKey } from '../../../utils/date';
import { isDue } from '../ruleForm';
import {
  fetchRecurringTransactions,
  runRecurringTransactions,
  selectRecurringError,
  selectRecurringLastRun,
  selectRecurringLoading,
  selectRecurringRules
} from '../store/recurringSlice';

/** The budget's repeating rules, soonest first, with the actions that act on all of them. */
export function useRecurringRules() {
  const dispatch = useAppDispatch();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const rules = useAppSelector(selectRecurringRules);
  const loading = useAppSelector(selectRecurringLoading) === 'pending';
  const error = useAppSelector(selectRecurringError);
  const lastRun = useAppSelector(selectRecurringLastRun);
  const [filter, setFilter] = useState<'all' | 'subscriptions'>('all');
  const [running, setRunning] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    if (budgetId) void dispatch(fetchRecurringTransactions());
  }, [dispatch, budgetId]);

  // The filter chips go with the last subscription, so go back to All with them.
  const hasSubscriptions = rules.some((rule) => rule.subscription);
  if (filter === 'subscriptions' && !hasSubscriptions) setFilter('all');

  const today = todayKey();
  const dueCount = useMemo(() => rules.filter((rule) => isDue(rule, today)).length, [rules, today]);
  const sorted = useMemo(
    () =>
      rules
        .filter((rule) => filter === 'all' || rule.subscription)
        .sort((a, b) => a.nextDate.localeCompare(b.nextDate)),
    [rules, filter]
  );

  const runDue = async () => {
    setRunning(true);
    await dispatch(runRecurringTransactions());
    setRunning(false);
  };

  const refresh = async () => {
    setRefreshing(true);
    await dispatch(fetchRecurringTransactions());
    setRefreshing(false);
  };

  return {
    rules,
    hasSubscriptions,
    sorted,
    dueCount,
    today,
    loading,
    error,
    lastRun,
    filter,
    setFilter,
    running,
    runDue,
    refreshing,
    refresh
  };
}
