import { Area, CartesianGrid, ComposedChart, Line, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { addDays, getLocaleDate } from '@/utils/date.utils';
import { formatSignedCurrency } from '@/utils/format';
import { AXIS_TICK, GRID_COLOR, axisCurrency } from '../reports/chartTheme';
import { TooltipCard } from '../reports/components/ReportParts';
import { itemNote, type PlanItem } from './forecast';
import styles from './Plan.module.css';

const dayMonth = (day: string) => getLocaleDate(day, { day: 'numeric', month: 'short' }, ['en-IN']);

/** Balances by day. A second line, if any, is what they are compared with. */
export function BalanceChart({
  from,
  balances,
  minimum = 0,
  items = [],
  compare,
  names = ['Balance', ''],
}: {
  from: string;
  balances: number[];
  minimum?: number;
  items?: PlanItem[];
  compare?: number[];
  names?: [string, string];
}) {
  const data = balances.map((balance, i) => ({ day: addDays(from, i), balance, other: compare?.[i] }));
  return (
    <>
      {compare && (
        <div className={styles.legend}>
          <span>
            <i style={{ background: 'var(--pl-line)' }} />
            {names[0]}
          </span>
          <span>
            <i style={{ background: 'var(--pl-second)' }} />
            {names[1]}
          </span>
        </div>
      )}
      <ResponsiveContainer width="100%" height={260} initialDimension={{ width: 600, height: 260 }}>
        <ComposedChart data={data} margin={{ top: 8, right: 8 }}>
          <CartesianGrid vertical={false} stroke={GRID_COLOR} />
          <XAxis dataKey="day" tickFormatter={dayMonth} axisLine={{ stroke: GRID_COLOR }} tickLine={false} tick={AXIS_TICK} minTickGap={40} />
          <YAxis axisLine={false} tickLine={false} width={56} tick={AXIS_TICK} tickFormatter={axisCurrency} />
          <Tooltip
            cursor={{ stroke: 'var(--color-border)', strokeWidth: 1 }}
            content={({ active, payload }) => {
              const point = payload?.[0]?.payload as (typeof data)[number] | undefined;
              if (!active || !point) return null;
              const moved = items.filter((i) => i.date === point.day);
              return (
                <TooltipCard
                  title={dayMonth(point.day)}
                  rows={[
                    { name: names[0], color: 'var(--pl-line)', value: formatSignedCurrency(point.balance) },
                    ...(point.other === undefined ? [] : [{ name: names[1], color: 'var(--pl-second)', value: formatSignedCurrency(point.other) }]),
                    ...moved.slice(0, 6).map((i) => ({
                      name: `${i.name}${itemNote(i) ? ` (${itemNote(i)})` : ''}`,
                      value: formatSignedCurrency(i.amount, true),
                    })),
                  ]}
                  footer={moved.length > 6 ? `and ${moved.length - 6} more` : undefined}
                />
              );
            }}
          />
          <ReferenceLine
            y={minimum}
            stroke="var(--color-text-secondary)"
            strokeDasharray="4 4"
            label={minimum > 0 ? { value: 'Minimum', position: 'insideTopLeft', fill: 'var(--muted)', fontSize: 12 } : undefined}
          />
          <Area
            type="stepAfter"
            dataKey="balance"
            stroke="var(--pl-line)"
            strokeWidth={2}
            fill="var(--pl-line)"
            fillOpacity={0.1}
            dot={false}
            isAnimationActive={false}
          />
          {compare && <Line type="stepAfter" dataKey="other" stroke="var(--pl-second)" strokeWidth={2} dot={false} isAnimationActive={false} />}
        </ComposedChart>
      </ResponsiveContainer>
    </>
  );
}
