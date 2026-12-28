import { useAppDispatch } from '../../app/hooks';
import { useCallback } from 'react';
import { useLoadAndSave } from '../../hooks/useLoadAndSave';
import { apiClient } from '../../utils/api';
import { toast } from '../../utils/toast.utils';
import { fetchRecurringTransactions } from '../recurring/store/recurringSlice';
import type { ExpectedTransaction } from '../owed/useExpectedPayments';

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
  /** The customer's number with the company, when it has one. */
  connection?: string;
  /** Why it needs the user, such as a PDF that couldn't be read. The amount may then be 0 and the due date empty. */
  problem?: string;
  /** The message it was read from can be shown. */
  fromMessage?: boolean;
  /** Its saved PDFs. */
  files?: { id: string; fileName: string }[];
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
/** The message a bill was read from. files are the names of its PDFs. */
export type BillMessage = { sender: string; subject?: string; text: string; receivedAt: string; files: string[] };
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

/** False when the email left out who, how much or when. The API names a bill with no payee "Bill from email". */
export const billFilledIn = (bill: Bill) =>
  bill.amount > 0 && Boolean(bill.dueDate) && bill.party !== 'Bill from email';

export const billOpen = (b: Bill) => b.status === 'upcoming' || b.status === 'unconfirmed';
/** Waiting for the user to fill it in or say what it is. */
export const billNeedsYou = (b: Bill) => billOpen(b) && Boolean(b.problem);
/** " · number ending 6677", to tell two connections with one company apart. */
export const billNumber = (b: Bill) => (b.connection ? ` · number ending ${b.connection.slice(-4)}` : '');
export const billTotal = (bills: Bill[]) =>
  Math.round(bills.filter((b) => billOpen(b) && !b.problem).reduce((sum, b) => sum + b.amount, 0) * 100) / 100;
/** Everything still to pay: open bills and what's left on card statements. */
export const toPay = (bills: Bill[], cards: CardDue[]) =>
  Math.round((billTotal(bills) + cards.reduce((sum, d) => sum + (d.status === 'paid' ? 0 : d.remaining), 0)) * 100) / 100;
/** What an open bill is waiting for, in words. */
export function billWaiting(b: Bill, today: string): string {
  const days = Math.round((Date.parse(b.dueDate) - Date.parse(today)) / 86400000);
  if (days < 0) return b.autopay ? 'Debit not seen yet' : 'Payment not seen yet';
  const when = days === 0 ? 'today' : days === 1 ? 'tomorrow' : `in ${days} days`;
  return b.autopay ? `Taken automatically ${when}` : `Due ${when}`;
}

/** Upcoming bills and payments that look like they repeat. */
export function useBills() {
  const dispatch = useAppDispatch();
  const { data, busy, error, reload, run } = useLoadAndSave(
    'bills',
    () =>
      Promise.all([
        apiClient.get<Bill[]>('bills'),
        apiClient.get<Repeating[]>('bills/suggestions'),
        apiClient.get<CardDue[]>('bills/cards'),
      ]),
    { loadFailed: 'Could not load your bills.' },
  );
  const [bills, repeating = [], cards = []] = data ?? [];
  return {
    bills,
    cards,
    repeating,
    busy,
    error,
    retry: reload,
    add: (input: BillInput) => run(() => apiClient.post('bills', input)),
    update: (b: Bill, change: Partial<BillInput>) =>
      run(() => apiClient.put(`bills/${b.id}`, { party: b.party, amount: b.amount, dueDate: b.dueDate, ...change })),
    pay: (b: Bill, transactionId: string) => run(() => apiClient.put(`bills/${b.id}/payment/${transactionId}`, {})),
    openFile: (b: Bill, file: string) =>
      apiClient.openFile(`bills/${b.id}/files/${file}`).catch(() => toast.error('Could not open this bill.')),
    unpay: (b: Bill) => run(() => apiClient.delete(`bills/${b.id}/payment`)),
    candidates: useCallback((id: string) => apiClient.get<ExpectedTransaction[]>(`bills/${id}/candidates`), []),
    /** The user's word that a card statement is settled, or taking it back. */
    settleCard: (d: CardDue, paid: boolean) => {
      const url = `bills/${d.statementId}/cards/${d.accountId}`;
      return run(() => (paid ? apiClient.put(url, {}) : apiClient.delete(url)));
    },
    /** Watches for the payment from now on. */
    track: (r: Repeating, autopay: boolean, subscription: boolean) =>
      run(async () => {
        await apiClient.post('recurring-transactions', {
          name: r.payee,
          accountId: r.accountId,
          payeeId: r.payeeId,
          categoryId: r.categoryId ?? null,
          amount: r.amount,
          note: '',
          frequency: 'MONTHLY',
          intervalCount: 1,
          nextDate: r.nextDate,
          mode: 'track',
          autopay,
          subscription,
        });
        void dispatch(fetchRecurringTransactions());
      }),
    dismiss: (r: Repeating) => run(() => apiClient.delete(`bills/suggestions/${r.payeeId}`)),
  };
}
export type Bills = ReturnType<typeof useBills>;
