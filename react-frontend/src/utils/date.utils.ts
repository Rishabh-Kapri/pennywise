const pad = (value: string) => value.padStart(2, '0');

const MONTHS = [
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December',
];
const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

export interface DateStyle {
  weekday?: 'long' | 'short';
  day?: 'numeric';
  month: 'long' | 'short';
  year?: 'numeric';
}

/**
 * The local day of `date` written as `toLocaleDateString` would, by hand:
 * the first `Intl` formatters a page builds hold up its first screen. 'en-IN'
 * reads "Fri, 11 Dec, 2026" (and "Sept"), 'en-US' reads "Dec 11, 2026".
 */
export function formatDate(date: Date, { weekday, day, month, year }: DateStyle, locale: 'en-IN' | 'en-US'): string {
  const index = date.getMonth();
  const american = locale === 'en-US';
  const name = month === 'long' ? MONTHS[index] : !american && index === 8 ? 'Sept' : MONTHS[index].slice(0, 3);
  const dayNumber = day ? String(date.getDate()) : '';
  const monthDay = (american ? [name, dayNumber] : [dayNumber, name]).filter(Boolean).join(' ');
  const full = year ? `${monthDay}${(american ? day : weekday === 'short' && month === 'short') ? ',' : ''} ${date.getFullYear()}` : monthDay;
  if (!weekday) return full;
  const dayName = WEEKDAYS[date.getDay()];
  return `${weekday === 'long' ? dayName : dayName.slice(0, 3)}, ${full}`;
}

const formatters = new Map<string, Intl.DateTimeFormat>();

/**
 * Returns the month key in format yyyy-mm
 * JS months start from 0, incrementing by 1 to match human language
 */
export function getCurrentMonthKey(): string {
  const date = new Date();
  const month = pad((date.getMonth() + 1).toString());
  return `${date.getFullYear()}-${month}`;
}

export function getPreviousMonthKey(monthKey: string): string {
  return addMonths(monthKey, -1);
}

/**
 * Returns the date formatted in locale format (e.g. en-US)
 */
export function getLocaleDate(
  dateStr: string,
  options: Intl.DateTimeFormatOptions = { month: 'short', day: 'numeric' },
  locales: string[] = ['en-US'],
): string {
  // A bare YYYY-MM or YYYY-MM-DD is a local day; new Date() would read it as UTC midnight.
  const date = /^\d{4}-\d{2}(-\d{2})?$/.test(dateStr)
    ? new Date(`${dateStr.length === 7 ? `${dateStr}-01` : dateStr}T00:00:00`)
    : new Date(dateStr);

  const { weekday, day, month, year, ...others } = options;
  const [locale] = locales;
  if (
    (locale === 'en-US' || locale === 'en-GB') &&
    !weekday &&
    (day === undefined || day === 'numeric') &&
    (month === 'long' || month === 'short') &&
    (year === undefined || year === 'numeric') &&
    Object.keys(others).length === 0 &&
    !Number.isNaN(date.getTime())
  ) {
    return formatDate(date, { day, month, year }, locale === 'en-US' ? 'en-US' : 'en-IN');
  }
  const key = JSON.stringify([locales, options]);
  let formatter = formatters.get(key);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat(locales, options);
    formatters.set(key, formatter);
  }
  return Number.isNaN(date.getTime()) ? 'Invalid Date' : formatter.format(date);
}

/**
 * Returns the month key in format yyyy-mm
 * JS months start from 0, incrementing by 1 to match human language
 */
export function getMonthKey(year: number, month: number): string {
  const monthStr = pad((month + 1).toString());
  return `${year}-${monthStr}`;
}

/**
 * Returns the today's date in format yyyy-mm-dd
 */
export function getTodaysDate(): string {
  return localDay(new Date());
}

export function localDay(date: Date): string {
  const month = pad((date.getMonth() + 1).toString());
  const day = pad(date.getDate().toString());
  return `${date.getFullYear()}-${month}-${day}`;
}

/** Shifts a YYYY-MM-DD date by whole days. Runs in UTC so DST never skips a day. */
export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/**
 * Shifts a month key (yyyy-mm) by delta months, handling year rollover
 */
export function addMonths(monthKey: string, delta: number): string {
  const [year, month] = monthKey.split('-');
  const date = new Date(parseInt(year, 10), parseInt(month, 10) - 1 + delta);
  return getMonthKey(date.getFullYear(), date.getMonth());
}

export function getSelectedMonthInHumanFormat(key: string): string {
  const [year, month] = key.split('-');

  const yearInt = parseInt(year, 10);
  const monthInt = parseInt(month, 10);
  const date = new Date(yearInt, monthInt - 1, 1);

  return `${formatDate(date, { month: 'short' }, 'en-US')}, ${year}`;
}

/** A YYYY-MM-DD day as "5 Mar 2026". */
export const shortDay = (day: string) =>
  getLocaleDate(day.slice(0, 10), { day: 'numeric', month: 'short', year: 'numeric' }, ['en-IN']);
