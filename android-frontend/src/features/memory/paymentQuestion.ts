import { useSyncExternalStore } from 'react';
import { apiClient } from '../../utils/api';
import { questionPath, type PaymentQuestion } from './learned';

export interface Asked extends PaymentQuestion {
  transactionId: string;
  budgetId?: string;
}

let asked: Asked | null = null;
const listeners = new Set<() => void>();

export function setQuestion(next: Asked | null) {
  asked = next;
  listeners.forEach((listener) => listener());
}

const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => void listeners.delete(listener);
};

export const useQuestion = () => useSyncExternalStore(subscribe, () => asked);

/**
 * Call after a person saves a payment's category. Asks what they meant when
 * that goes against where its payee usually goes.
 */
export async function askAboutPayment(transactionId: string, budgetId?: string) {
  // An earlier question about this payment may no longer fit.
  if (asked?.transactionId === transactionId) setQuestion(null);
  const question = await apiClient.get<PaymentQuestion | null>(questionPath(transactionId)).catch(() => null);
  if (question) setQuestion({ ...question, transactionId, budgetId });
}
