import { useCallback, useEffect, useRef, useState } from 'react';
import { apiClient, errorMessage, toast } from '@/utils';
import { BILL_POLL_MS, settled, type Bill, type BillFinish } from '../../bill';

/** The user's added bills, followed while one is being read. onChanged runs when they changed the transactions. */
export function useBills(budgetId: string | undefined, onChanged: () => void) {
  const [bills, setBills] = useState<Bill[]>([]);
  const latest = useRef<Bill[]>([]);
  const changed = useRef(onChanged);
  changed.current = onChanged;

  const show = useCallback((next: Bill[]) => {
    latest.current = next;
    setBills(next);
  }, []);

  const load = useCallback(async () => {
    try {
      const next = (await apiClient.get<Bill[]>('receipts')) ?? [];
      const reload = settled(latest.current, next);
      show(next);
      if (reload) changed.current();
    } catch {
      // the next look may work
    }
  }, [show]);

  useEffect(() => {
    show([]);
    if (budgetId) void load();
  }, [budgetId, load, show]);

  const reading = bills.some((bill) => bill.status === 'reading');
  useEffect(() => {
    if (!reading) return;
    const timer = setInterval(() => void load(), BILL_POLL_MS);
    return () => clearInterval(timer);
  }, [reading, load]);

  /** Runs one action and shows how things stand after it. False when it failed. */
  const act = async (work: () => Promise<unknown>, failed: string, changes = true): Promise<boolean> => {
    try {
      await work();
      if (changes) changed.current();
      return true;
    } catch (err) {
      toast.error(failed, { description: errorMessage(err, 'Please try again.') });
      return false;
    } finally {
      await load();
    }
  };

  return {
    bills,
    add: (accountId: string, files: File[]) => {
      const form = new FormData();
      form.append('accountId', accountId);
      for (const file of files) form.append('pages', file);
      return act(() => apiClient.postForm<Bill>('receipts', form), "Couldn't add the bill", false);
    },
    finish: (id: string, body: BillFinish | { transactionId: string }) =>
      act(() => apiClient.post(`receipts/${id}/finish`, body), "Couldn't add the bill"),
    separate: (id: string) => act(() => apiClient.post(`receipts/${id}/separate`, {}), "Couldn't take the bill off that payment"),
    readAgain: (id: string) => act(() => apiClient.post(`receipts/${id}/read`, {}), "Couldn't read it again", false),
    clear: (id: string) => act(() => apiClient.delete(`receipts/${id}`), "Couldn't remove the bill", false),
  };
}

export type Bills = ReturnType<typeof useBills>;
