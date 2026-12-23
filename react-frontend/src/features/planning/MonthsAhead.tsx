import { useState } from 'react';
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { Card } from '@/components/common/Card/Card';
import { getSelectedMonthInHumanFormat } from '@/utils/date.utils';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { AXIS_TICK, CURSOR_FILL, GRID_COLOR, axisCurrency, formatMonthTick } from '../reports/chartTheme';
import { TooltipCard } from '../reports/components/ReportParts';
import { runningLeft, whyText, type MonthPreviews } from './forecast';
import { useResource } from './useResource';
import styles from './Plan.module.css';

/** What the next months will ask for, and the income that has to pay for it. */
export function MonthsAhead() {
  const { data, error } = useResource<MonthPreviews>('planning/preview?count=6');
  const [open, setOpen] = useState('');
  if (!data) return <p className={styles.muted}>{error || 'Loading…'}</p>;
  const left = runningLeft(data);
  const chart = data.months.map((m) => ({ month: m.month, needed: m.needed, income: m.income }));
  return (
    <Card title="Months ahead">
      <div className={styles.legend}>
        <span>
          <i style={{ background: 'var(--pl-income)' }} />
          Income expected
        </span>
        <span>
          <i style={{ background: 'var(--pl-line)' }} />
          Needed
        </span>
      </div>
      <ResponsiveContainer width="100%" height={200} initialDimension={{ width: 600, height: 200 }}>
        <BarChart data={chart} margin={{ top: 8, right: 8 }} barGap={2} barCategoryGap="30%">
          <CartesianGrid vertical={false} stroke={GRID_COLOR} />
          <XAxis dataKey="month" tickFormatter={formatMonthTick} axisLine={{ stroke: GRID_COLOR }} tickLine={false} tick={AXIS_TICK} />
          <YAxis axisLine={false} tickLine={false} width={56} tick={AXIS_TICK} tickFormatter={axisCurrency} />
          <Tooltip
            cursor={{ fill: CURSOR_FILL }}
            content={({ active, payload }) => {
              const m = payload?.[0]?.payload as (typeof chart)[number] | undefined;
              if (!active || !m) return null;
              return (
                <TooltipCard
                  title={getSelectedMonthInHumanFormat(m.month)}
                  rows={[
                    { name: 'Income expected', color: 'var(--pl-income)', value: formatCurrency(m.income) },
                    { name: 'Needed', color: 'var(--pl-line)', value: formatCurrency(m.needed) },
                  ]}
                />
              );
            }}
          />
          <Bar dataKey="income" fill="var(--pl-income)" radius={[4, 4, 0, 0]} maxBarSize={22} isAnimationActive={false} />
          <Bar dataKey="needed" fill="var(--pl-line)" radius={[4, 4, 0, 0]} maxBarSize={22} isAnimationActive={false} />
        </BarChart>
      </ResponsiveContainer>
      <ul className={styles.list}>
        {data.months.map((m, i) => (
          <li key={m.month}>
            <button
              type="button"
              className={styles.lineButton}
              aria-expanded={open === m.month}
              onClick={() => setOpen(open === m.month ? '' : m.month)}
            >
              <span className={styles.row}>
                <span className={styles.stack}>
                  <span className={styles.name}>{getSelectedMonthInHumanFormat(m.month)}</span>
                  <span className={styles.muted}>
                    {formatCurrency(m.toAssign)} still to find
                    {m.assigned > 0 && `, ${formatCurrency(m.assigned)} assigned already`}
                  </span>
                </span>
                <span className={left[i] < 0 ? `${styles.amount} ${styles.bad}` : styles.amount}>
                  {left[i] < 0 ? `${formatCurrency(left[i])} short by then` : `${formatCurrency(left[i])} left by then`}
                </span>
              </span>
            </button>
            {open === m.month && (
              <div className={styles.detail}>
                <ul>
                  {m.lines.map((l) => (
                    <li key={l.id ?? l.name} className={styles.row}>
                      <span>
                        {l.name}{' '}
                        <span className={styles.muted}>
                          · {whyText[l.why]}
                          {l.overspent ? `, plus ${formatCurrency(l.overspent)} overspent` : ''}
                        </span>
                      </span>
                      <span className={styles.amount}>
                        {formatCurrency(l.needed)}
                        {l.assigned ? <span className={styles.muted}> · {formatCurrency(l.assigned)} assigned</span> : null}
                      </span>
                    </li>
                  ))}
                  {!m.lines.length && <li className={styles.muted}>Nothing known yet.</li>}
                </ul>
              </div>
            )}
          </li>
        ))}
      </ul>
      <p className={styles.muted}>
        Income here is only expected. It isn’t in Ready to Assign ({formatSignedCurrency(data.readyToAssign)}) until it arrives.
      </p>
    </Card>
  );
}
