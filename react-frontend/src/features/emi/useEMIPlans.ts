import { useEffect, useState } from 'react';
import { apiClient } from '../../utils/api';
import type { ExpectedTransaction } from '../owed/useExpectedPayments';

export type EMIPlan = {
  id: string;
  purchase: ExpectedTransaction;
  months: number;
  instalment: number;
  firstDate: string;
  total: number;
  paid: number;
  remaining: number;
  credit?: ExpectedTransaction | null;
  /** credit_missing: instalments post too, so the purchase may be counted twice. */
  status: 'upfront' | 'converted' | 'credit_missing';
  instalments: ExpectedTransaction[];
  creditCandidates: ExpectedTransaction[];
};
export type EMIPlanInput = { months: number; instalment: number; firstDate: string };

export const emiRemaining = (plans: EMIPlan[]) =>
  Math.round(plans.reduce((sum, p) => sum + p.remaining, 0) * 100) / 100;
/** Which entry counts as spending, in words. */
export const emiSpending = (p: EMIPlan) =>
  p.status === 'converted'
    ? 'The credit cancels the purchase. Each instalment is the spending.'
    : p.status === 'credit_missing'
      ? 'Instalments are posting but the credit that cancels the purchase is missing, so it may be counted twice.'
      : 'The purchase is the spending, so instalments on the statement are left out.';
/** Empty until the fields make a plan. */
export function readEMI(months: string, instalment: string, firstDate: string): EMIPlanInput | undefined {
  const n = Number(months);
  if (!Number.isInteger(n) || n < 1 || n > 120 || !/^\d+(\.\d{1,2})?$/.test(instalment) || !firstDate) return undefined;
  return Number(instalment) > 0 ? { months: n, instalment: Number(instalment), firstDate } : undefined;
}

/** Card purchases converted to EMI: all of them, or the one a transaction belongs to. */
export function useEMIPlans(transactionId?: string, onChanged?: () => void) {
  const [plans, setPlans] = useState<EMIPlan[]>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);
  useEffect(() => {
    let live = true;
    apiClient.get<EMIPlan[]>(transactionId ? `emi-plans?transactionId=${transactionId}` : 'emi-plans').then(
      (list) => {
        if (!live) return;
        setPlans(list);
        setError('');
      },
      () => {
        if (live) setError('Could not load card EMIs.');
      },
    );
    return () => {
      live = false;
    };
  }, [transactionId, reload]);
  const run = async (call: () => Promise<unknown>) => {
    if (busy) return false;
    setBusy(true);
    setError('');
    try {
      await call();
      setReload((v) => v + 1);
      onChanged?.();
      return true;
    } catch (e) {
      setError(e instanceof Error && e.message ? e.message : 'Could not save this.');
      return false;
    } finally {
      setBusy(false);
    }
  };
  return {
    plans,
    busy,
    error,
    retry: () => setReload((v) => v + 1),
    save: (purchaseId: string, input: EMIPlanInput) => run(() => apiClient.put('emi-plans', { purchaseId, ...input })),
    remove: (p: EMIPlan) => run(() => apiClient.delete(`emi-plans/${p.id}`)),
    confirmCredit: (p: EMIPlan, creditId: string, useCategory: boolean) =>
      run(() => apiClient.put(`emi-plans/${p.id}/credit/${creditId}?useCategory=${useCategory}`, {})),
    unlinkCredit: (p: EMIPlan) => run(() => apiClient.delete(`emi-plans/${p.id}/credit`)),
    unlinkInstalment: (p: EMIPlan, transactionId: string) =>
      run(() => apiClient.delete(`emi-plans/${p.id}/instalments/${transactionId}`)),
  };
}
export type EMIPlans = ReturnType<typeof useEMIPlans>;
