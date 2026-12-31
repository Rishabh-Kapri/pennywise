import { useCallback, useEffect, useRef, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { useAppSelector } from '../../app/hooks';
import { apiClient } from '../../utils/api';
import { onLive } from '../websocket/live';

/** A reminder. It leaves the list by itself once its reason is gone. */
export type Alert = {
  id: string;
  kind: 'bill' | 'card' | 'repeat' | 'owed' | 'sync' | 'review';
  title: string;
  body: string;
  read: boolean;
  createdAt: string;
};

/**
 * The budget's open reminders. They load again when the server says they
 * changed, after imports, and on moving to another page, since what was just
 * done there may have settled one.
 */
export function useAlerts() {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const { pathname } = useLocation();
  const liveVersion = useAppSelector((state) => state.jobs.liveVersion);
  const [loaded, setLoaded] = useState<{ budgetId: string; list: Alert[] }>();
  const request = useRef(0);
  const reload = useCallback(() => {
    if (!budgetId) return;
    const id = ++request.current;
    apiClient.get<Alert[]>('alerts').then(
      (list) => {
        if (id === request.current) setLoaded({ budgetId, list });
      },
      // What was shown stays; the next reload tries again.
      () => undefined,
    );
  }, [budgetId]);
  useEffect(reload, [reload, pathname]);
  useEffect(() => onLive((event) => event.type === 'alerts' && reload()), [reload]);
  useEffect(() => {
    if (!liveVersion) return;
    const timer = setTimeout(reload, 3000);
    return () => clearTimeout(timer);
  }, [liveVersion, reload]);
  const alerts = loaded && loaded.budgetId === budgetId ? loaded.list : [];
  /** One reminder, or all of them. */
  const markRead = (id?: string) => {
    request.current++; // a reload already on its way doesn't know about this
    setLoaded((now) => now && { ...now, list: now.list.map((a) => (!id || a.id === id ? { ...a, read: true } : a)) });
    apiClient.put(id ? `alerts/${id}/read` : 'alerts/read', {}).catch(reload);
  };
  return { alerts, unread: alerts.filter((a) => !a.read).length, reload, markRead };
}
