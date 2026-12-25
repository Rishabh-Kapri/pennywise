import type { ExpectedTransaction } from '../owed/useExpectedPayments';

// No imports that run: the bills widget uses this headlessly, without the store.

export type Bill = {
  id: string;
  ruleId?: string | null;
  party: string;
  account?: string;
  accountId?: string | null;
  dueDate: string;
  amount: number;
  /** From a tracked payment; the bill itself hasn't arrived. */
  estimated: boolean;
  autopay: boolean;
  /** unconfirmed: due with no payment seen, which doesn't mean unpaid. */
  status: 'upcoming' | 'unconfirmed' | 'paid' | 'dismissed';
  payment?: ExpectedTransaction | null;
  suggestion?: ExpectedTransaction | null;
};
/** What a card's newest statement asks for, apart from spending since. */
export type CardDue = {
  statementId: string;
  accountId: string;
  card: string;
  dueDate: string;
  total: number;
  minimum?: number | null;
  paid: number;
  remaining: number;
  newSpending: number;
  status: 'due' | 'unconfirmed' | 'paid';
  confirmed?: boolean;
};
export type BillInput = { party: string; amount: number; dueDate: string; closed?: '' | 'paid' | 'dismissed' };
/** A payee paid every month that nothing tracks yet. */
export type Repeating = {
  payeeId: string;
  payee: string;
  accountId: string;
  account: string;
  categoryId?: string | null;
  amount: number;
  fixed: boolean;
  lastDate: string;
  nextDate: string;
};

export const billOpen = (b: Bill) => b.status === 'upcoming' || b.status === 'unconfirmed';
export const billTotal = (bills: Bill[]) =>
  Math.round(bills.filter(billOpen).reduce((sum, b) => sum + b.amount, 0) * 100) / 100;
/** Everything still to pay: open bills and what's left on card statements. */
export const toPay = (bills: Bill[], cards: CardDue[]) =>
  Math.round((billTotal(bills) + cards.reduce((sum, d) => sum + (d.status === 'paid' ? 0 : d.remaining), 0)) * 100) / 100;
/** What an open bill is waiting for, in words. */
export function billWaiting(b: Pick<Bill, 'dueDate' | 'autopay'>, today: string): string {
  const days = Math.round((Date.parse(b.dueDate) - Date.parse(today)) / 86400000);
  if (days < 0) return b.autopay ? 'Debit not seen yet' : 'Payment not seen yet';
  const when = days === 0 ? 'today' : days === 1 ? 'tomorrow' : `in ${days} days`;
  return b.autopay ? `Taken automatically ${when}` : `Due ${when}`;
}
