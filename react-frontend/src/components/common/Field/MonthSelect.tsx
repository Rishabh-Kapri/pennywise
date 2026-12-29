import { getCurrentMonthKey } from '@/utils/date.utils';
import { Select } from './Field';
import styles from './Field.module.css';

const MONTHS = Array.from({ length: 12 }, (_, i) => new Date(2000, i, 1).toLocaleString('en-IN', { month: 'long' }));
const key = (year: number, month: number) => `${year}-${String(month).padStart(2, '0')}`;

/**
 * Picks a month, YYYY-MM or '' for none. Use it instead of
 * <input type="month">, which Firefox and desktop Safari show as a text box.
 * Choosing only a month or a year fills in the other.
 */
export function MonthSelect({
  id,
  label = 'Month',
  value,
  onChange,
  min,
  max,
  required,
  size,
}: {
  id?: string;
  /** Names the month's select when no <label> points at id. The year's is always "<label> year". */
  label?: string;
  value: string;
  onChange: (month: string) => void;
  min?: string;
  max?: string;
  /** There is no "none" to go back to. */
  required?: boolean;
  size?: 'sm' | 'md';
}) {
  const now = getCurrentMonthKey();
  const [year, month] = value ? value.split('-').map(Number) : [0, 0];
  const first = Math.min(Number((min || key(Number(now.slice(0, 4)) - 15, 1)).slice(0, 4)), year || Infinity);
  const last = Math.max(max ? Number(max.slice(0, 4)) : Number(now.slice(0, 4)) + 40, year);
  const allowed = (k: string) => (!min || k >= min) && (!max || k <= max);
  const pick = (y: number, m: number) => {
    const k = key(y, m);
    onChange(min && k < min ? min : max && k > max ? max : k);
  };
  const pickMonth = (m: number) => {
    if (!m) return onChange('');
    if (year) return pick(year, m);
    // The next time that month comes round.
    const from = min && min > now ? min : now;
    const y = Number(from.slice(0, 4));
    pick(key(y, m) >= from ? y : y + 1, m);
  };
  return (
    <span className={styles.month}>
      <Select id={id} aria-label={id ? undefined : label} size={size} required={required} value={month || ''} onChange={(e) => pickMonth(Number(e.target.value))}>
        {!(required && value) && <option value="">Month</option>}
        {MONTHS.map((name, i) => (
          <option key={name} value={i + 1} disabled={!!year && !allowed(key(year, i + 1))}>
            {name}
          </option>
        ))}
      </Select>
      <Select
        aria-label={`${label} year`}
        size={size}
        value={year || ''}
        onChange={(e) => (e.target.value ? pick(Number(e.target.value), month || 12) : onChange(''))}
      >
        {!(required && value) && <option value="">Year</option>}
        {Array.from({ length: last - first + 1 }, (_, i) => first + i).map((y) => (
          <option key={y} value={y}>
            {y}
          </option>
        ))}
      </Select>
    </span>
  );
}
