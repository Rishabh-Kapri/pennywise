export function getCurrentMonthKey(date = new Date()): string {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}`;
}

export function shiftMonth(month: string, delta: number): string {
  const [year, monthNumber] = month.split('-').map(Number);
  const date = new Date(year, (monthNumber || 1) - 1 + delta, 1);
  return getCurrentMonthKey(date);
}

const MONTHS = [
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December'
];
const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

interface DateStyle {
  weekday?: 'long' | 'short';
  day?: boolean;
  month: 'long' | 'short';
  year?: boolean;
}

/**
 * The UTC day of `date` as `Intl` writes it for en-IN ("Fri, 11 Dec, 2026", and
 * "Sept"), by hand: Hermes takes milliseconds to build each formatter, and the
 * first screen needs several. en-US only differs here in "Sep".
 */
function formatUtc(date: Date, { weekday, day, month, year }: DateStyle, locale: 'en-IN' | 'en-US' = 'en-IN'): string {
  const index = date.getUTCMonth();
  const name = month === 'long' ? MONTHS[index] : locale === 'en-IN' && index === 8 ? 'Sept' : MONTHS[index].slice(0, 3);
  const text = `${day ? `${date.getUTCDate()} ` : ''}${name}${year ? `${weekday === 'short' && month === 'short' ? ',' : ''} ${date.getUTCFullYear()}` : ''}`;
  if (!weekday) return text;
  const dayName = WEEKDAYS[date.getUTCDay()];
  return `${weekday === 'long' ? dayName : dayName.slice(0, 3)}, ${text}`;
}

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
  return formatUtc(utcMonth(month), { month: 'long', year: true });
}

/** ₹1,23,456 in whole rupees and en-IN grouping, without `Intl` for the same reason as `formatUtc`. */
export function formatCurrency(amount: number, options?: { signed?: boolean }): string {
  const value = Number.isFinite(amount) ? amount : 0;
  const digits = String(Math.round(Math.abs(value)));
  const grouped = digits.length > 3 ? `${digits.slice(0, -3).replace(/\B(?=(\d\d)+$)/g, ',')},${digits.slice(-3)}` : digits;
  const formatted = `₹${grouped}`;

  if (!options?.signed) {
    return value < 0 ? `-${formatted}` : formatted;
  }
  if (value > 0) return `+${formatted}`;
  if (value < 0) return `-${formatted}`;
  return formatted;
}

/** With paise when there are any, for amounts that must match to the paisa. */
export function formatExactCurrency(amount: number): string {
  const cents = Math.round(Math.abs(amount) * 100);
  const paise = cents % 100;
  return `${amount < 0 ? '-' : ''}${formatCurrency(Math.floor(cents / 100))}${paise ? `.${String(paise).padStart(2, '0')}` : ''}`;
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
    day: true,
    month: 'short',
    year: !sameYear
  });
}

/** "Friday, 11 December", for today. */
export function formatToday(): string {
  return formatUtc(utcDay(todayKey()), { weekday: 'long', day: true, month: 'long' });
}

/** "14 Oct" */
export function formatDayMonth(date: string): string {
  const parsed = utcDay(date);
  return Number.isNaN(parsed.getTime()) ? date : formatUtc(parsed, { day: true, month: 'short' });
}

/** "14 Oct 2026", for a YYYY-MM-DD date or the date part of a timestamp. */
export function formatDayMonthYear(date: string): string {
  const parsed = utcDay(date.slice(0, 10));
  return Number.isNaN(parsed.getTime()) ? date : formatUtc(parsed, { day: true, month: 'short', year: true });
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
  return formatUtc(date, { month: style, year: !sameYear });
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
