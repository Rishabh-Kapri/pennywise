import { useState } from 'react';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import demo from './DemoPanel.module.css';
import styles from './ForecastDemo.module.css';

/** Days after 23 Dec, and the balance from that day on. */
const START = 31905;
const EVENTS = [
  { day: 5, amount: -14200 },
  { day: 7, amount: -21800 },
  { day: 9, amount: 120000 },
  { day: 10, amount: -28000 },
  { day: 11, amount: -36900 },
];
const DAYS = 21, W = 1120, H = 340, TOP = 128000, BOTTOM = -16000;
const x = (day: number) => (day / DAYS) * W;
const y = (amount: number) => ((TOP - amount) / (TOP - BOTTOM)) * H;
const SHORT = 4095;

export function ForecastDemo() {
  const [covered, setCovered] = useState(false);
  const from = START + (covered ? SHORT : 0);
  let balance = from;
  let line = `M0 ${y(balance)}`;
  for (const { day, amount } of EVENTS) {
    balance += amount;
    line += `H${x(day)}V${y(balance)}`;
  }
  line += `H${W}`;
  const lowest = from - 36000;
  return (
    <div className={demo.panel}>
      <div className={styles.warning} data-ok={covered || undefined} aria-live="polite">
        <div>
          <p>{covered ? 'Everyday Bank covers both bills' : 'Everyday Bank runs short on 30 Dec'}</p>
          <small>
            {covered
              ? `With ${formatCurrency(SHORT)} moved from Rainy Day Savings, it gets to your salary without going below zero.`
              : `It needs ${formatCurrency(SHORT)} more until money arrives on 1 Jan. Moving it from Rainy Day Savings would cover it.`}
          </small>
        </div>
        <button type="button" className={demo.choice} aria-pressed={covered} onClick={() => setCovered(!covered)}>
          {covered ? 'Without the transfer' : 'See it with the transfer'}
        </button>
      </div>
      <div className={styles.chart}>
        <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={`Everyday Bank balance for three weeks from 23 December. Lowest ${formatSignedCurrency(lowest)} on 30 December, then ${formatCurrency(120000)} arrives on 1 January.`}>
          {[100000, 50000].map((v) => (
            <path key={v} d={`M0 ${y(v)}H${W}`} className={styles.grid} />
          ))}
          <path d={`${line}V${y(0)}H0Z`} className={styles.area} />
          <path d={`M0 ${y(0)}H${W}`} className={styles.zero} />
          <path d={line} className={styles.balance} />
        </svg>
        <span className={styles.mark} data-tone={covered ? undefined : 'late'} style={{ left: `${(8 / DAYS) * 100}%`, top: `${(y(lowest) / H) * 100}%` }}>
          <i />
          <b>{formatSignedCurrency(lowest)}</b> on 30 Dec
        </span>
        <span className={styles.mark} style={{ left: `${(10 / DAYS) * 100}%`, top: `${(y(from + 84000) / H) * 100}%` }} data-side="right">
          <b>+{formatCurrency(120000)}</b> salary, 1 Jan
        </span>
      </div>
      <div className={styles.axis} aria-hidden>
        <span>23 Dec</span>
        <span>30 Dec</span>
        <span>6 Jan</span>
        <span>13 Jan</span>
      </div>
    </div>
  );
}
