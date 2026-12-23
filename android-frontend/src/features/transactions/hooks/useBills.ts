import { useCallback, useEffect, useRef, useState } from 'react';
import { Alert } from 'react-native';
import { useFocusEffect } from '@react-navigation/native';
import { apiClient } from '../../../utils/api';
import { BILL_POLL_MS, settled, type Bill, type BillFinish } from '../bill';

/** A picked or scanned page, as React Native's FormData takes it. */
export interface BillPage {
  uri: string;
  name: string;
  type: string;
}

/** The user's added bills, followed while one is being read. onChanged runs when they changed the transactions. */
export function useBills(budgetId: string | undefined, onChanged: () => void) {
  const [bills, setBills] = useState<Bill[]>([]);
  const latest = useRef<Bill[]>([]);
  const changed = useRef(onChanged);
  changed.current = onChanged;
  const budget = useRef(budgetId);
  budget.current = budgetId;

  const load = useCallback(async () => {
    const asked = budget.current;
    try {
      const next = (await apiClient.get<Bill[]>('receipts')) ?? [];
      if (budget.current !== asked) return; // another budget was opened meanwhile
      const reload = settled(latest.current, next);
      latest.current = next;
      setBills(next);
      if (reload) changed.current();
    } catch {
      // the next look may work, and an older server has no bills
    }
  }, []);

  useEffect(() => {
    latest.current = [];
    setBills([]);
  }, [budgetId]);

  useFocusEffect(
    useCallback(() => {
      if (budgetId) void load();
    }, [budgetId, load])
  );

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
      Alert.alert(failed, err instanceof Error ? err.message : 'Please try again.');
      return false;
    } finally {
      await load();
    }
  };

  return {
    bills,
    add: (accountId: string, pages: BillPage[]) => {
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
