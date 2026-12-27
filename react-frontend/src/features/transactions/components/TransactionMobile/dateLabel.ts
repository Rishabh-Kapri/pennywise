import { getLocaleDate } from '@/utils/date.utils';
import type { Transaction } from '../../types/transaction.types';
import { formatSourceTime } from '../../utils/sourceTime';

/** The day, with the time a bank message gave when there is one. */
export function dateLabel(txn: Transaction, options?: Intl.DateTimeFormatOptions) {
  const date = getLocaleDate(txn.date, options);
  const time = formatSourceTime(txn.occurredAt);
  return time ? `${date} · ${time}` : date;
}
