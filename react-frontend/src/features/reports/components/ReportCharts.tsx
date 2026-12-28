import { useState, type ReactNode } from 'react';
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { ChartBar } from '@phosphor-icons/react';
import { Card } from '@/components/common/Card/Card';
import { Segmented } from '@/components/common';
import { formatCurrency } from '@/utils/format';
import { monthLabel, type Monthly } from '../cashFlow';
import { AXIS_TICK, COLORS, CURSOR_FILL, GRID_COLOR, axisCurrency, formatMonthTick } from '../chartTheme';
import { Legend, MonthTable, TooltipCard, type MonthTableRow } from './ReportParts';

const VIEW_OPTIONS = [
  { value: 'chart', label: 'Chart' },
  { value: 'table', label: 'Table' },
] as const;

const OTHER_KEY = '__other__';

interface TrendCardProps {
  title: string;
  icon?: ReactNode;
  months: string[];
  /** The same figures as the chart, for the table view. */
  rows: MonthTableRow[];
  /** Shown under either view. */
  footer?: ReactNode;
  children: ReactNode;
}

/** A chart of months that can be switched to a table. */
export function TrendCard({ title, icon = <ChartBar size={18} />, months, rows, footer, children }: TrendCardProps) {
  const [view, setView] = useState<'chart' | 'table'>('chart');
  return (
    <Card
      title={title}
      icon={icon}
      actions={<Segmented label="View" options={VIEW_OPTIONS} value={view} onChange={setView} />}
    >
      {view === 'chart' ? children : <MonthTable months={months} rows={rows} />}
      {footer}
    </Card>
  );
}

export function ChartFrame({ height, children }: { height: number; children: ReactNode }) {
  return (
    <ResponsiveContainer width="100%" height={height} initialDimension={{ width: 600, height }}>
      {children}
    </ResponsiveContainer>
  );
}

/** Grid lines, months along the bottom and money up the side. */
export function MonthAxes({ baseline = true }: { baseline?: boolean }) {
  return (
    <>
      <CartesianGrid vertical={false} stroke={GRID_COLOR} />
      <XAxis
        dataKey="month"
        tickFormatter={formatMonthTick}
        axisLine={baseline && { stroke: GRID_COLOR }}
        tickLine={false}
        tick={AXIS_TICK}
        minTickGap={8}
      />
      <YAxis axisLine={false} tickLine={false} width={56} tick={AXIS_TICK} tickFormatter={axisCurrency} />
    </>
  );
}

interface StackItem {
  id: string;
  name: string;
  monthly: Monthly;
}

interface StackedTrendCardProps {
  title: string;
  height: number;
  months: string[];
  named: (StackItem & { color: string })[];
  /** Folded into one "Other" series. */
  rest: StackItem[];
  rows: MonthTableRow[];
}

/** Each month as one bar, stacked from the named series and "Other". */
export function StackedTrendCard({ title, height, months, named, rest, rows }: StackedTrendCardProps) {
  const series = [
    ...named.map(({ id, name, color }) => ({ key: id, name, color })),
    ...(rest.length > 0 ? [{ key: OTHER_KEY, name: `Other (${rest.length})`, color: COLORS.other }] : []),
  ];
  const data = months.map((month) => {
    const row: Record<string, number | string> = { month };
    for (const item of named) row[item.id] = Math.max(item.monthly[month] ?? 0, 0);
    if (rest.length > 0) {
      row[OTHER_KEY] = Math.max(
        rest.reduce((sum, item) => sum + (item.monthly[month] ?? 0), 0),
        0,
      );
    }
    return row;
  });

  return (
    <TrendCard title={title} months={months} rows={rows}>
      <Legend items={series} />
      <ChartFrame height={height}>
        <BarChart data={data} barCategoryGap="24%">
          <MonthAxes />
          <Tooltip
            cursor={{ fill: CURSOR_FILL }}
            content={({ active, payload, label }) => {
              if (!active || !payload?.length) return null;
              const entries = [...payload]
                .filter((entry) => Number(entry.value) > 0)
                .reverse()
                .map((entry) => ({
                  name: String(entry.name),
                  color: String(entry.color),
                  value: formatCurrency(Number(entry.value)),
                }));
              const total = payload.reduce((sum, entry) => sum + Number(entry.value ?? 0), 0);
              return (
                <TooltipCard
                  title={monthLabel(String(label))}
                  rows={entries}
                  footer={`Total ${formatCurrency(total)}`}
                />
              );
            }}
          />
          {series.map((s, i) => (
            <Bar
              key={s.key}
              dataKey={s.key}
              name={s.name}
              stackId="month"
              fill={s.color}
              stroke="var(--dash-surface)"
              strokeWidth={1}
              radius={i === series.length - 1 ? [4, 4, 0, 0] : 0}
              maxBarSize={28}
              isAnimationActive={false}
            />
          ))}
        </BarChart>
      </ChartFrame>
    </TrendCard>
  );
}
