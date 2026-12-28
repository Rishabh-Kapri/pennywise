import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useAppSelector } from '../../../app/hooks';
import { fetchReviewInbox } from '../reviewApi';
import { withoutSettled, type SettledRuns } from '../reviewList';
import type { InboundMessage, InboundMessageList } from '../types';
import { useJobsChanged } from './useJobsChanged';
import { errorText } from '../../../utils/errors';

export interface ReviewInbox {
  items: InboundMessage[];
  /** Every message waiting, not only the page in items. */
  count: number;
  loaded: boolean;
  error: string | null;
  reload: () => Promise<void>;
  /** Takes messages off the list right away, before the server's list says so. */
  settle: (messages: InboundMessage[]) => void;
}

/** The messages parked for a person, newest first. */
export function useReviewInbox(limit: number): ReviewInbox {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const [list, setList] = useState<{ budgetId: string; data: InboundMessageList } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [settled, setSettled] = useState<SettledRuns>({});
  const request = useRef(0);

  const reload = useCallback(async () => {
    if (!budgetId) return;
    const id = ++request.current;
    try {
      const data = await fetchReviewInbox(limit);
      if (id !== request.current) return;
      setList({ budgetId, data });
      setError(null);
    } catch (err) {
      if (id === request.current) setError(errorText(err, "Couldn't load the messages to review"));
    }
  }, [budgetId, limit]);

  useJobsChanged(reload);

  // The focus reload only runs when the screen is shown, not when the budget changes under it.
  const loadedFor = useRef(budgetId);
  useEffect(() => {
    if (loadedFor.current === budgetId) return;
    loadedFor.current = budgetId;
    void reload();
  }, [budgetId, reload]);

  const settle = useCallback((messages: InboundMessage[]) => {
    setSettled((current) => ({ ...current, ...Object.fromEntries(messages.map((m) => [m.id, m.reportJobId])) }));
  }, []);

  // Another budget's messages are never shown while this one's load.
  const data = list && list.budgetId === budgetId ? list.data : null;
  const view = useMemo(() => withoutSettled(data, settled), [data, settled]);
  return { ...view, loaded: data !== null, error, reload, settle };
}
