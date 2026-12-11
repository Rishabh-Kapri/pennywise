export function getCurrentMonthKey(date = new Date()): string {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}`;
}

export function shiftMonth(month: string, delta: number): string {
  const [year, monthNumber] = month.split('-').map(Number);
  const date = new Date(year, (monthNumber || 1) - 1 + delta, 1);
  return getCurrentMonthKey(date);
}

/**
 * Formatters are kept: Hermes takes milliseconds to build one, and a list
 * formats several values per row. Each is built on first use so app start
 * doesn't pay for them.
 *
 * Date formatters are pinned to UTC and only given UTC dates (`utcDay`,
 * `utcMonth`). A kept formatter holds on to the time zone it was built in, so
 * a phone that changes zone would otherwise show yesterday's date.
 */
const dateFormatters = new Map<string, Intl.DateTimeFormat>();

function formatUtc(date: Date, options: Intl.DateTimeFormatOptions, locale = 'en-IN'): string {
  const key = `${locale}|${options.weekday ?? ''}|${options.day ?? ''}|${options.month ?? ''}|${options.year ?? ''}`;
  let formatter = dateFormatters.get(key);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat(locale, { ...options, timeZone: 'UTC' });
    dateFormatters.set(key, formatter);
  }
  return formatter.format(date);
}

let rupees: Intl.NumberFormat | undefined;

/** Midnight UTC on a YYYY-MM-DD date (a longer timestamp counts as its date). */
function utcDay(date: string): Date {
  return new Date(`${date.slice(0, 10)}T00:00:00Z`);
}

/** The first of a YYYY-MM month, in UTC. */
function utcMonth(month: string): Date {
  const [year, monthNumber] = month.split('-').map(Number);
  return new Date(Date.UTC(year, (monthNumber || 1) - 1, 1));
}

export function getSelectedMonthInHumanFormat(month: string): string {
  if (!month) return '';
  return formatUtc(utcMonth(month), { month: 'long', year: 'numeric' });
}

export function formatCurrency(amount: number, options?: { signed?: boolean }): string {
  const value = Number.isFinite(amount) ? amount : 0;
  rupees ??= new Intl.NumberFormat('en-IN', {
    style: 'currency',
    currency: 'INR',
    minimumFractionDigits: 0,
    maximumFractionDigits: 0
  });
  const formatted = rupees.format(Math.abs(value));

  if (!options?.signed) {
    return value < 0 ? `-${formatted}` : formatted;
  }
  if (value > 0) return `+${formatted}`;
  if (value < 0) return `-${formatted}`;
  return formatted;
}

export function formatShortDate(dateString: string): string {
  const date = new Date(dateString);
  if (Number.isNaN(date.getTime())) return dateString;
  return new Intl.DateTimeFormat('en-IN', {
    day: '2-digit',
    month: 'short',
    year: 'numeric'
  }).format(date);
}

/** Today as a local YYYY-MM-DD (not UTC: an early-morning entry is still today). */
export function todayKey(date = new Date()): string {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`;
}

/** Shifts a YYYY-MM-DD date by whole days. Runs in UTC so DST never skips a day. */
export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** "Today", "Yesterday", else "Mon, 19 Oct" (with the year when it isn't this one). */
export function formatRelativeDay(date: string, today = todayKey()): string {
  if (date === today) return 'Today';
  if (date === addDays(today, -1)) return 'Yesterday';
  const parsed = utcDay(date);
  if (Number.isNaN(parsed.getTime())) return date;
  const sameYear = parsed.getUTCFullYear() === new Date().getFullYear();
  return formatUtc(parsed, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    ...(sameYear ? {} : { year: 'numeric' })
  });
}

/** "14 Oct" */
export function formatDayMonth(date: string): string {
  const parsed = utcDay(date);
  return Number.isNaN(parsed.getTime()) ? date : formatUtc(parsed, { day: 'numeric', month: 'short' });
}

/** "Oct ’25" for a YYYY-MM key; just "Oct" without the year. */
export function formatMonthShort(month: string, withYear = true): string {
  const name = formatUtc(utcMonth(month), { month: 'short' }, 'en-US');
  return withYear ? `${name} ’${month.slice(2, 4)}` : name;
}

/** "October", or "October 2025" when it isn't this year. */
export function formatMonthName(month: string, style: 'long' | 'short' = 'long'): string {
  const date = utcMonth(month);
  const sameYear = date.getUTCFullYear() === new Date().getFullYear();
  return formatUtc(date, sameYear ? { month: style } : { month: style, year: 'numeric' });
}

/** Compact INR for chart axes and dense labels: ₹1.2L, ₹45K, ₹2Cr. */
export function formatCompactCurrency(amount: number): string {
  const abs = Math.abs(amount);
  const sign = amount < 0 ? '−' : '';
  const trim = (value: number) => value.toFixed(1).replace(/\.0$/, '');
  if (abs >= 1e7) return `${sign}₹${trim(abs / 1e7)}Cr`;
  if (abs >= 1e5) return `${sign}₹${trim(abs / 1e5)}L`;
  if (abs >= 1e3) return `${sign}₹${trim(abs / 1e3)}K`;
  return `${sign}₹${Math.round(abs)}`;
}

/** −₹1,191 / +₹500 (with `plus`) / ₹0, rounded to the rupee, with a true minus sign. */
export function formatSignedCurrency(amount: number, plus = false): string {
  const rounded = Math.round(amount);
  const body = formatCurrency(Math.abs(rounded));
  if (rounded < 0) return `−${body}`;
  if (rounded > 0 && plus) return `+${body}`;
  return body;
}
