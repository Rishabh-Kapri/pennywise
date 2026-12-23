import { useCallback, useEffect, useState } from 'react';
import { useAppSelector } from '../../app/hooks';
import { apiClient } from '../../utils/api';

/**
 * One API answer, kept until the path or the budget changes, and the writes
 * that change it. The last answer stays up while the next one loads.
 */
export function useResource<T>(path: string) {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const [loaded, setLoaded] = useState<{ key: string; data: T }>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [version, setVersion] = useState(0);
  const key = `${budgetId}:${path}`;
  useEffect(() => {
    if (!budgetId) return;
    let live = true;
    apiClient.get<T>(path).then(
      (data) => {
        if (!live) return;
        setLoaded({ key: `${budgetId}:${path}`, data });
        setError('');
      },
      (e) => {
        if (live) setError(e instanceof Error && e.message ? e.message : 'Could not load this.');
      },
    );
    return () => {
      live = false;
    };
  }, [budgetId, path, version]);
  const reload = useCallback(() => setVersion((v) => v + 1), []);
  /** Runs a write, then loads the answer again. True when it worked. */
  const run = async (call: () => Promise<unknown>) => {
    if (busy) return false;
    setBusy(true);
    setError('');
    try {
      await call();
      reload();
      return true;
    } catch (e) {
      setError(e instanceof Error && e.message ? e.message : 'Could not save this.');
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { data: loaded?.key === key ? loaded.data : undefined, busy, error, reload, run };
}
