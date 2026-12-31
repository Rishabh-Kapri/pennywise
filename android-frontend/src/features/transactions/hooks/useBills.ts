import { useCallback, useEffect, useRef, useState } from 'react';
import { apiClient } from '../../../utils/api';
import { useAlertedAction } from '../../../utils/useAlertedAction';
import { useJobsChanged } from '../../jobs/hooks/useJobsChanged';
import type { PickedFile } from '../../documents/pickFiles';
import { READING_LOST_MS } from '../receipt';
import { settled, type Bill, type BillFinish } from '../bill';

/** The user's added bills, followed while one is being read. onChanged runs when they changed the transactions. */
export function useBills(budgetId: string | undefined, onChanged: () => void) {
  const [bills, setBills] = useState<Bill[]>([]);
  const latest = useRef({ budgetId, onChanged, bills });
  Object.assign(latest.current, { budgetId, onChanged, bills });
  const { run } = useAlertedAction();

  const request = useRef(0);
  const load = useCallback(async () => {
    if (!budgetId) return;
    const id = ++request.current;
    // the next look may work, and an older server has no bills
    const next = await apiClient
      .get<Bill[] | null>('receipts')
      .then((list) => list ?? [])
      .catch(() => null);
    // another budget may have been opened meanwhile, or a newer look started
    if (!next || latest.current.budgetId !== budgetId || id !== request.current) return;
    const reload = settled(latest.current.bills, next);
    latest.current.bills = next;
    setBills(next);
    if (reload) latest.current.onChanged();
  }, [budgetId]);

  const shownFor = useRef(budgetId);
  useEffect(() => {
    if (shownFor.current === budgetId) return; // the screen loads itself when shown
    shownFor.current = budgetId;
    setBills([]);
    void load();
  }, [budgetId, load]);
  useJobsChanged(() => void load(), 'receiptVersion');
  useEffect(() => {
    if (!bills.some((bill) => bill.status === 'reading')) return;
    const timer = setTimeout(() => void load(), READING_LOST_MS);
    return () => clearTimeout(timer);
  }, [bills, load]);

  /** Runs one action and shows how things stand after it. False when it failed. */
  const act = async (work: () => Promise<unknown>, failed: string, changes = true): Promise<boolean> => {
    const worked = await run(work, failed);
    if (worked && changes) latest.current.onChanged();
    await load();
    return worked;
  };

  return {
    bills,
    add: (accountId: string, pages: PickedFile[]) => {
      const form = new FormData();
      form.append('accountId', accountId);
      for (const page of pages) form.append('pages', page as unknown as Blob);
      return act(() => apiClient.postForm<Bill>('receipts', form), "Couldn't add the bill", false);
    },
    finish: (id: string, body: BillFinish | { transactionId: string }) =>
      act(() => apiClient.post(`receipts/${id}/finish`, body), "Couldn't add the bill"),
    separate: (id: string) => act(() => apiClient.post(`receipts/${id}/separate`, {}), "Couldn't take the bill off that payment"),
    readAgain: (id: string) => act(() => apiClient.post(`receipts/${id}/read`, {}), "Couldn't read it again", false),
    clear: (id: string) => act(() => apiClient.delete(`receipts/${id}`), "Couldn't remove the bill", false)
  };
}

export type Bills = ReturnType<typeof useBills>;
