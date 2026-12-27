import type { ChartSeries } from '../../components/charts';
import { chartColors } from '../../theme';
import { monthLabel, type Monthly } from './cashFlow';

type SeriesLine = { id: string; name: string; monthly: Monthly };

/** One stacked bar per month: a series for each named line, and the rest summed as Other. */
export function stackedSeries(months: string[], named: SeriesLine[], rest: SeriesLine[], colorOf: (id: string) => string) {
  const otherMonthly: Monthly = {};
  for (const line of rest) {
    for (const [month, value] of Object.entries(line.monthly)) otherMonthly[month] = (otherMonthly[month] ?? 0) + value;
  }
  const lines = [
    ...named.map((line) => ({ key: line.id, label: line.name, color: colorOf(line.id), monthly: line.monthly })),
    ...(rest.length
      ? [{ key: '__other__', label: `Other (${rest.length})`, color: chartColors.other, monthly: otherMonthly }]
      : [])
  ];
  const series: ChartSeries[] = lines.map(({ key, label, color }) => ({ key, label, color }));
  const columns = months.map((month) => ({
    key: month,
    label: monthLabel(month, months.length > 12),
    values: Object.fromEntries(lines.map((line) => [line.key, Math.max(line.monthly[month] ?? 0, 0)]))
  }));
  return { series, columns };
}
