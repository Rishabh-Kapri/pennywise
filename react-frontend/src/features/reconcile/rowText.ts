import { formatDecimal } from '@/utils/format';

/** "01 Oct" from the API's YYYY-MM-DD; anything else is shown as it came. */
export function shortDay(date: string): string {
  const d = new Date(`${date.slice(0, 10)}T00:00:00`);
  return Number.isNaN(d.getTime()) ? date : d.toLocaleDateString(undefined, { day: '2-digit', month: 'short' });
}

/** Keeps paise: a reconciliation that rounds hides the 0.76 it is about. */
export const signedText = (value: number) => `${value < 0 ? '−' : '+'}${formatDecimal(Math.abs(value))}`;
