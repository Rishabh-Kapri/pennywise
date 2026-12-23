import { useEffect, useState } from 'react';
import { useAppSelector } from '../../app/hooks';
import { apiClient } from '../../utils/api';

/** How far the budget's automatic imports can be trusted. */
export type SyncStatus = {
  connected: boolean;
  /** Bank emails after this may be missing. */
  incompleteSince?: string | null;
  /** When a message last became a transaction, unlike the last check. */
  lastImportAt?: string | null;
  /** Imports that gave up in the last 30 days. */
  failed: number;
  /** The signed-in member's own mailboxes. */
  mailboxes: { id: string; lastImportAt?: string | null }[];
};

export function useSyncStatus() {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const [loaded, setLoaded] = useState<{ budgetId: string; status: SyncStatus }>();
  useEffect(() => {
    if (!budgetId) return;
    let live = true;
    apiClient.get<SyncStatus>('sync-status').then(
      (status) => {
        if (live) setLoaded({ budgetId, status });
      },
      // Only a note beside other numbers, so a failed load says nothing.
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [budgetId]);
  return loaded?.budgetId === budgetId ? loaded?.status : undefined;
}
