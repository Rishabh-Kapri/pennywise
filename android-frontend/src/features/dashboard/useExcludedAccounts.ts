import { useCallback, useEffect, useState } from 'react';
import AsyncStorage from '@react-native-async-storage/async-storage';

const excludedKey = (budgetId: string) => `pennywise.dashboard.excludedAccounts.${budgetId}`;

/** Accounts unticked from the balance, per budget. Stores the left-out ones so a new account counts by default. */
export function useExcludedAccounts(budgetId?: string) {
  const [excluded, setExcluded] = useState<Set<string>>(new Set());

  useEffect(() => {
    setExcluded(new Set());
    if (!budgetId) return;
    let cancelled = false;
    AsyncStorage.getItem(excludedKey(budgetId))
      .then((raw) => {
        const ids: unknown = JSON.parse(raw ?? '[]');
        if (!cancelled && Array.isArray(ids)) setExcluded(new Set(ids.filter((id): id is string => typeof id === 'string')));
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [budgetId]);

  const toggle = useCallback(
    (accountId: string) => {
      setExcluded((current) => {
        const next = new Set(current);
        if (next.has(accountId)) next.delete(accountId);
        else next.add(accountId);
        if (budgetId) void AsyncStorage.setItem(excludedKey(budgetId), JSON.stringify([...next]));
        return next;
      });
    },
    [budgetId]
  );

  return [excluded, toggle] as const;
}
