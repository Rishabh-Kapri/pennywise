import { useState } from 'react';
import { Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, YAxis } from 'recharts';
import { Button } from '@/components/common';
import { Card } from '@/components/common/Card/Card';
import { getSelectedMonthInHumanFormat } from '@/utils/date.utils';
import { formatSignedCurrency } from '@/utils/format';
import { TooltipCard } from '../reports/components/ReportParts';
import { TITLES, healthValue, known, type Health, type Indicator } from './health';
import { useResource } from './useResource';
import styles from './Plan.module.css';

function IndicatorCard({ i }: { i: Indicator }) {
  const [open, setOpen] = useState(false);
  const say = (v: number | null) => healthValue(i, v, formatSignedCurrency);
  const points = known(i);
  const moves = points.some((p) => p.value !== points[0].value);
  return (
    <li>
      <Card title={TITLES[i.key]}>
        <p className={styles.figure}>{say(i.value)}</p>
        {moves && (
          <ResponsiveContainer width="100%" height={64} initialDimension={{ width: 260, height: 64 }}>
            <LineChart data={points} margin={{ top: 6, right: 6, bottom: 6, left: 6 }}>
              <YAxis hide domain={[(min: number) => Math.min(min, 0), (max: number) => Math.max(max, 0)]} />
              <ReferenceLine y={0} stroke="var(--line)" />
              <Tooltip
                cursor={{ stroke: 'var(--color-border)', strokeWidth: 1 }}
                content={({ active, payload }) => {
                  const p = payload?.[0]?.payload as (typeof points)[number] | undefined;
                  return active && p ? (
                    <TooltipCard title={getSelectedMonthInHumanFormat(p.month)} rows={[{ name: TITLES[i.key], value: say(p.value) }]} />
                  ) : null;
                }}
              />
              <Line dataKey="value" stroke="var(--pl-line)" strokeWidth={2} dot={false} isAnimationActive={false} />
            </LineChart>
          </ResponsiveContainer>
        )}
        {i.note && <p className={styles.muted}>{i.note}</p>}
        {(i.inputs.length > 0 || points.length > 1) && (
          <div className={styles.foot}>
            <Button variant="link" aria-expanded={open} aria-label={`How ${TITLES[i.key]} is worked out`} onClick={() => setOpen(!open)}>
              {open ? 'Hide' : 'How it’s worked out'}
            </Button>
          </div>
        )}
        {open && (
          <div className={styles.detail}>
            <ul>
              {i.inputs.map((x) => (
                <li key={x.label} className={styles.row}>
                  <span>{x.label}</span>
                  <span className={styles.amount}>
                    {formatSignedCurrency(x.amount)}
                    {x.unit ? ` ${x.unit}` : ''}
                  </span>
                </li>
              ))}
            </ul>
            {points.length > 1 && (
              <ul>
                {[...points].reverse().map((p) => (
                  <li key={p.month} className={styles.row}>
                    <span className={styles.muted}>{getSelectedMonthInHumanFormat(p.month)}</span>
                    <span className={styles.amount}>{say(p.value)}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </Card>
    </li>
  );
}

/** Seven indicators side by side. There's no combined score. */
export function HealthTab() {
  const { data, error } = useResource<Health>('planning/health');
  if (!data) return <p className={styles.muted}>{error || 'Loading…'}</p>;
  return (
    <ul className={styles.tiles} aria-label="Financial health">
      {data.indicators.map((i) => (
        <IndicatorCard key={i.key} i={i} />
      ))}
    </ul>
  );
}
