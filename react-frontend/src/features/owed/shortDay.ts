import { getLocaleDate } from '@/utils/date.utils';

/** A YYYY-MM-DD day as "5 Mar 2026". */
export const shortDay = (day: string) =>
  getLocaleDate(day.slice(0, 10), { day: 'numeric', month: 'short', year: 'numeric' }, ['en-IN']);
