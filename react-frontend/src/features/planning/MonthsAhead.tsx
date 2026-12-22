import { useState } from 'react';
import { getSelectedMonthInHumanFormat } from '@/utils/date.utils';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { runningLeft, whyText, type MonthPreviews } from './forecast';
import { useResource } from './useResource';
import styles from './Plan.module.css';

/** What the next months will ask for, and the income that has to pay for it. */
export function MonthsAhead() {
  const { data, error } = useResource<MonthPreviews>('planning/preview?count=6');
  const [open, setOpen] = useState('');
  if (!data) return <p className={styles.muted}>{error || 'Loading…'}</p>;
  const left = runningLeft(data);
  return (
    <section className={styles.card} aria-label="Months ahead">
      <div>
        <h2>Months ahead</h2>
        <p className={styles.muted}>
          Income here is only expected. It isn’t in Ready to Assign ({formatSignedCurrency(data.readyToAssign)}) until it
          arrives.
        </p>
      </div>
      <ul className={styles.lines}>
        {data.months.map((m, i) => (
          <li key={m.month} className={styles.line}>
            <button
              type="button"
              className={styles.lineButton}
              aria-expanded={open === m.month}
              onClick={() => setOpen(open === m.month ? '' : m.month)}
            >
              <span className={styles.row}>
                <span className={styles.name}>{getSelectedMonthInHumanFormat(m.month)}</span>
                <span className={left[i] < 0 ? styles.bad : styles.amount}>
                  {left[i] < 0 ? `${formatCurrency(left[i])} short by then` : `${formatCurrency(left[i])} left by then`}
                </span>
              </span>
              <span className={styles.muted}>
                Needs {formatCurrency(m.needed)} · {formatCurrency(m.assigned)} assigned already ·{' '}
                {formatCurrency(m.toAssign)} still to find · {formatCurrency(m.income)} of income expected
              </span>
            </button>
            {open === m.month && (
              <div className={styles.detail}>
                <ul>
                  {m.lines.map((l) => (
                    <li key={l.id ?? l.name} className={styles.row}>
                      <span>
                        {l.name} <span className={styles.muted}>· {whyText[l.why]}{l.overspent ? `, plus ${formatCurrency(l.overspent)} overspent` : ''}</span>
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
    </section>
  );
}
