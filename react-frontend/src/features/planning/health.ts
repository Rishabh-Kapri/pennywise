export type Indicator = {
  key: 'savings' | 'emergency' | 'debt' | 'fixed' | 'cash' | 'networth' | 'goals';
  unit: 'percent' | 'months' | 'money' | 'goals';
  /** Empty when there isn't enough to work it out; the note says why. */
  value: number | null;
  of?: number;
  note?: string;
  inputs: { label: string; amount: number; unit?: 'left' }[];
  trend: { month: string; value: number | null }[];
};
export type Health = { month: string; indicators: Indicator[] };

export const TITLES: Record<Indicator['key'], string> = {
  savings: 'Savings rate',
  emergency: 'Emergency coverage',
  debt: 'Debt payments, of income',
  fixed: 'Fixed commitments, of income',
  cash: 'Liquid cash',
  networth: 'Net worth growth, a year',
  goals: 'Goals on track',
};
export function healthValue(i: Pick<Indicator, 'unit' | 'of'>, value: number | null, money: (v: number) => string): string {
  if (value === null) return '–';
  if (i.unit === 'percent') return `${value}%`.replace('-', '−');
  if (i.unit === 'months') return `${value} ${value === 1 ? 'month' : 'months'}`;
  if (i.unit === 'goals') return `${value} of ${i.of ?? 0}`;
  return money(value);
}
/** The months a trend has something for. */
export const known = (i: Indicator) => i.trend.filter((p): p is { month: string; value: number } => p.value !== null);
