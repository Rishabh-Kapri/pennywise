import { readableDay } from '../../utils/day';
import { rupees } from '../transactions/split';
import type { ExpectedPayment, ExpectedTransaction } from './useExpectedPayments';

// How money owed reads on its row. The same file as the other app's: a test compares them.

export const isOpen = (e: ExpectedPayment) => e.status === 'waiting' || e.status === 'overdue';
export const remaining = (e: ExpectedPayment) => Math.max(0, Math.round((e.amount - e.received) * 100) / 100);

/** What was said about a credit while this screen is open, which Undo takes back. */
export type ExpectedAnswer = {
  credit: ExpectedTransaction;
  matched: boolean;
  /** Where the money went, when it took the purchase's category. */
  into?: string;
};

/** Where it stands, as a row's title. */
export function expectedTitle({ kind, party, status, follow }: ExpectedPayment): string {
  const refund = kind === 'refund';
  if (status === 'received') return refund ? `Refund from ${party} received` : `${party} paid you back`;
  if (status === 'closed') return refund ? `Refund from ${party} no longer expected` : `${party} no longer owes you`;
  if (follow?.state === 'found') return refund ? `Refund from ${party} may be here` : `${party} may have paid you back`;
  if (status === 'overdue' || follow?.state === 'check') return `Still waiting on ${party}`;
  if (refund) return `Refund from ${party} is on its way`;
  return kind === 'lent' ? `${party} owes you` : `${party} will pay you back`;
}

/** The sentence under it: the amount, and what is being done about it. */
export function expectedText(e: ExpectedPayment): string {
  if (!isOpen(e)) {
    if (e.received === 0) return `None of the ${rupees(e.amount)} came back.`;
    return e.received < e.amount
      ? `${rupees(e.received)} of ${rupees(e.amount)} came back.`
      : `${rupees(e.received)} came back.`;
  }
  const left = `${rupees(remaining(e))} to come.`;
  // The other texts name the amount themselves.
  return e.follow?.state === 'watching' || !e.follow ? [left, e.follow?.text].filter(Boolean).join(' ') : e.follow.text;
}

/** The row's title and sentence right after an answer. */
export function answeredText(e: ExpectedPayment, { credit, matched, into }: ExpectedAnswer): { title: string; text: string } {
  if (!matched) return { title: `Still waiting on ${e.party}`, text: 'You won’t be asked about that payment again.' };
  const amount = rupees(credit.amount);
  return {
    title: isOpen(e) ? `Part of it from ${e.party} received` : expectedTitle(e),
    text: [
      into ? `${amount} went back into ${into}.` : `${amount} came in on ${readableDay(credit.date)}.`,
      isOpen(e) && `${rupees(remaining(e))} to come.`,
    ]
      .filter(Boolean)
      .join(' '),
  };
}

/** "3 days late", or nothing while there's time. */
export function lateText({ status, dueDate }: ExpectedPayment, today: string): string {
  if (status !== 'overdue' || !dueDate) return '';
  const days = Math.round((Date.parse(today) - Date.parse(dueDate)) / 86400000);
  return days > 0 ? `${days} ${days === 1 ? 'day' : 'days'} late` : '';
}

/**
 * The rows in the order they were first seen, those asking something on top.
 * An answered one keeps its place, though the server lists it further down.
 */
export function inPlace(places: Map<string, number>, rows: ExpectedPayment[]): ExpectedPayment[] {
  const fresh = rows.filter((e) => !places.has(e.id));
  for (const e of [...fresh.filter((e) => e.suggestion), ...fresh.filter((e) => !e.suggestion)]) places.set(e.id, places.size);
  return [...rows].sort((a, b) => places.get(a.id)! - places.get(b.id)!);
}
