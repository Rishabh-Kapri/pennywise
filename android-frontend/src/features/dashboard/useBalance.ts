import { useMemo, useState } from 'react';
import { useAppSelector } from '../../app/hooks';
import { addDays, todayKey } from '../../utils/date';
import {
  ACTIVITY_DAYS,
  buildBalanceHistory,
  selectActivityWindow,
  selectDashboardAccounts
} from './store/dashboardSlice';
import { useExcludedAccounts } from './useExcludedAccounts';

export const RANGES = [
  { value: '1m', label: '1M', days: 30 },
  { value: '3m', label: '3M', days: 91 },
  { value: '6m', label: '6M', days: ACTIVITY_DAYS }
] as const;
type Range = (typeof RANGES)[number]['value'];

export function useBalance() {
  const accounts = useAppSelector(selectDashboardAccounts);
  const activity = useAppSelector((state) => state.dashboard.activity);
  const activityWindow = useAppSelector(selectActivityWindow);
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const [excluded, toggle] = useExcludedAccounts(budgetId);
  const [range, setRange] = useState<Range>('3m');
  const today = todayKey();

  const { ids, total } = useMemo(() => {
    const included = new Set<string>();
    let sum = 0;
    for (const account of accounts) {
      if (!account.id || excluded.has(account.id)) continue;
      included.add(account.id);
      sum += account.balance ?? 0;
    }
    return { ids: included, total: sum };
  }, [accounts, excluded]);

  const history = useMemo(() => {
    if (!activityWindow.start || !ids.size) return [];
    const days = RANGES.find((option) => option.value === range)?.days ?? ACTIVITY_DAYS;
    const rangeStart = addDays(today, -days);
    const start = rangeStart > activityWindow.reliableStart ? rangeStart : activityWindow.reliableStart;
    return buildBalanceHistory(total, activity, ids, start, today);
  }, [activity, activityWindow, ids, range, today, total]);

  return { accounts, ids, total, history, range, setRange, toggle };
}

export type Balance = ReturnType<typeof useBalance>;
