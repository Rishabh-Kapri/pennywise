/**
 * How the app writes amounts, counts and sizes. Money is Indian rupees in the
 * en-IN grouping (1,23,456) everywhere; negative amounts use a true minus (−).
 */

/**
 * `Intl.NumberFormat('en-IN')` by hand: the first formatter a page builds
 * takes longer than drawing a whole screen of amounts, and every screen needs
 * them at once. `minimumFractionDigits` is `min`, `maximumFractionDigits` `max`.
 */
function groupDigits(value: number, min: number, max: number): string {
  const abs = Math.abs(value);
  // Outside this the steps below lose digits; no amount gets there.
  if (!(abs < 1e12)) {
    return new Intl.NumberFormat('en-IN', { minimumFractionDigits: min, maximumFractionDigits: max }).format(abs);
  }
  // Rounds the number as written (1.005 → 1.01), like Intl. `toFixed` rounds
  // the binary value just below it.
  const scaled = abs < 1e-6 ? '0' : String(Math.round(Number(`${abs}e${max}`)));
  const digits = scaled.padStart(max + 1, '0');
  const whole = max > 0 ? digits.slice(0, -max) : digits;
  const decimals = max > 0 ? digits.slice(-max) : '';
  let kept = decimals.length;
  while (kept > min && decimals[kept - 1] === '0') kept -= 1;
  const grouped =
    whole.length > 3 ? `${whole.slice(0, -3).replace(/\B(?=(\d\d)+$)/g, ',')},${whole.slice(-3)}` : whole;
  return kept > 0 ? `${grouped}.${decimals.slice(0, kept)}` : grouped;
}

const isNegative = (value: number) => value < 0 || Object.is(value, -0);

const rupees = (amount: number, min: number, max: number) =>
  `${isNegative(amount) ? '-' : ''}₹${groupDigits(amount, min, max)}`;

const plain = (value: number, min: number, max: number) =>
  `${isNegative(value) ? '-' : ''}${groupDigits(value, min, max)}`;

/** ₹1,23,456 in whole rupees. The sign is dropped so callers control +/− display. */
export function formatCurrency(amount: number): string {
  return rupees(Math.abs(amount), 0, 0);
}

/** −₹1,191 / +₹500 (with `plus`) / ₹0, in whole rupees. */
export function formatSignedCurrency(amount: number, plus = false): string {
  const rounded = Math.round(amount);
  if (rounded < 0) return `−${formatCurrency(rounded)}`;
  if (rounded > 0 && plus) return `+${formatCurrency(rounded)}`;
  return formatCurrency(rounded);
}

/** ₹1,23,456.50, with paise. */
export function formatAmount(amount: number): string {
  return rupees(amount, 2, 2);
}

/** Whole rupees unless there are paise; `|| 0` keeps -0 from rendering as "-₹0". */
export function formatBudgetAmount(amount: number): string {
  return rupees(amount || 0, 0, 2);
}

/** Compact INR for axis ticks and dense labels, e.g. ₹1.2L, ₹45K. */
export function formatCompactCurrency(amount: number): string {
  const abs = Math.abs(amount);
  const sign = amount < 0 ? '-' : '';
  if (abs >= 10000000) return `${sign}₹${trimZero(abs / 10000000)}Cr`;
  if (abs >= 100000) return `${sign}₹${trimZero(abs / 100000)}L`;
  if (abs >= 1000) return `${sign}₹${trimZero(abs / 1000)}K`;
  return `${sign}₹${Math.round(abs)}`;
}

/**
 * Compact INR for a chart axis whose ticks are `step` apart: as many decimals
 * as the step needs (₹2.75L, ₹3L), so neighbouring ticks never read the same.
 */
export function formatTickCurrency(amount: number, step: number): string {
  const abs = Math.abs(amount);
  const sign = amount < 0 ? '−' : '';
  const [unit, suffix] = abs >= 1e7 ? [1e7, 'Cr'] : abs >= 1e5 ? [1e5, 'L'] : abs >= 1e3 ? [1e3, 'K'] : [1, ''];
  const ratio = step / unit;
  let decimals = 0;
  while (decimals < 2 && Math.abs(ratio * 10 ** decimals - Math.round(ratio * 10 ** decimals)) > 1e-6) decimals += 1;
  const digits = (abs / unit).toFixed(decimals);
  return `${sign}₹${decimals ? digits.replace(/\.?0+$/, '') : digits}${suffix}`;
}

function trimZero(value: number): string {
  return value.toFixed(1).replace(/\.0$/, '');
}

/** Whole rupees without the symbol, e.g. 1,59,006. */
export function formatDigits(amount: number): string {
  return plain(Math.abs(Math.round(amount)), 0, 0);
}

/** Two decimals without the symbol, as statements print them: 1,59,006.50. */
export function formatDecimal(amount: number): string {
  return plain(amount, 2, 2);
}

/** A count in the en-IN grouping: 1,00,000. */
export function formatCount(n: number): string {
  return plain(n, 0, 3);
}

/** Card reward points with their sign: +1,250 pts / −40 pts. */
export function formatPoints(n: number): string {
  return `${n < 0 ? '−' : '+'}${formatCount(Math.abs(n))} pts`;
}

/**
 * What model calls cost, from millionths of a US dollar (as the providers
 * report it). Small amounts keep two significant digits, since one message
 * often costs a fraction of a cent: $0, <$0.0001, $0.0042, $0.42, $12.30.
 */
export function formatUsd(micros: number): string {
  const dollars = micros / 1_000_000;
  if (dollars === 0) return '$0';
  if (dollars < 0.0001) return '<$0.0001';
  if (dollars < 0.01) return `$${dollars.toPrecision(2).replace(/0+$/, '')}`;
  if (dollars < 1000) return `$${dollars.toFixed(2)}`;
  return `$${new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 }).format(dollars)}`;
}

/** A token count, short: 840, 4.1k, 2.3M. */
export function formatTokens(n: number): string {
  if (n < 1000) return String(n);
  if (n < 1_000_000) return `${trimZero(n / 1000)}k`;
  return `${trimZero(n / 1_000_000)}M`;
}

/** 512 B, 84 KB, 2.3 MB */
export function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/**
 * A model's confidence as a percentage. Steps report it as 0–1 and some older
 * records as 0–100, so a value up to 1 is read as a share.
 */
export function confidencePercent(value: number): number {
  return Math.max(0, Math.min(value <= 1 ? value * 100 : value, 100));
}

/** 87%, 4.5%, or — when there's no confidence. */
export function formatConfidence(value?: number | null): string {
  if (value === null || value === undefined) return '—';
  const percent = confidencePercent(value);
  return `${percent.toFixed(percent >= 10 ? 0 : 1)}%`;
}

export type ConfidenceLevel = 'high' | 'medium' | 'low' | 'unknown';

/** How sure a prediction was, in the buckets chips and meters are coloured by. */
export function confidenceLevel(value?: number | null): ConfidenceLevel {
  if (value === null || value === undefined) return 'unknown';
  const percent = confidencePercent(value);
  if (percent >= 80) return 'high';
  if (percent >= 50) return 'medium';
  return 'low';
}
