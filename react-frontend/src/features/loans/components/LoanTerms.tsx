import { useState } from 'react';
import { Button } from '@/components/common';
import { formatCurrency } from '@/utils/format';
import { isDay, isMoney, isRate, today, type LoanLinks, type LoanTerm } from '../useLoanLinks';
import styles from './LoanOverview.module.css';

const day = (value: string) =>
  new Date(value + 'T00:00:00').toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' });

/** Rate and EMI from the loan's first day. */
export function LoanTerms({ links: l, onEditStart }: { links: LoanLinks; onEditStart: () => void }) {
  const [draft, setDraft] = useState<{ date: string; rate: string; amount: string; existing: boolean }>();
  if (!l.ready) return l.error ? <button onClick={l.refresh}>{l.error} Retry</button> : null;
  const begin = (t?: LoanTerm) =>
    setDraft({
      date: t?.effectiveOn ?? today(),
      rate: String(t?.rate ?? l.current?.rate ?? ''),
      amount: String(t?.amount ?? l.current?.amount ?? ''),
      existing: !!t,
    });
  const replaces = !!draft && !draft.existing && l.terms.some((t) => t.effectiveOn === draft.date);
  const valid = !!draft && isDay(draft.date) && draft.date > l.start && isRate(draft.rate) && isMoney(draft.amount);
  const save = async () => {
    if (draft && valid && (await l.saveTerm(draft.date, Number(draft.amount), Number(draft.rate)))) setDraft(undefined);
  };
  return (
    <section className={styles.links} aria-label="Rate and EMI history">
      <div className={styles.linkRow}>
        <strong>Rate and EMI history</strong>
        {!draft && (
          <Button size="sm" variant="secondary" onClick={() => begin()}>
            Add a change
          </Button>
        )}
      </div>
      {draft && (
        <div className={styles.links}>
          <div className={styles.linkRow}>
            {draft.existing ? (
              <span>From {day(draft.date)}</span>
            ) : (
              <label>
                Effective from{' '}
                <input type="date" value={draft.date} onChange={(e) => setDraft({ ...draft, date: e.target.value })} />
              </label>
            )}
            <label>
              Annual rate %{' '}
              <input
                inputMode="decimal"
                value={draft.rate}
                onChange={(e) => setDraft({ ...draft, rate: e.target.value })}
              />
            </label>
            <label>
              EMI ₹{' '}
              <input
                inputMode="decimal"
                value={draft.amount}
                onChange={(e) => setDraft({ ...draft, amount: e.target.value })}
              />
            </label>
          </div>
          <small>
            {draft.date <= l.start
              ? `Choose a date after the loan started on ${l.start}. Use Edit for the first rate.`
              : replaces
                ? 'This replaces the change already on this date.'
                : 'Earlier months keep their rate. If the lender changed only the rate, leave the EMI as it is.'}
          </small>
          <div className={styles.linkRow}>
            <Button size="sm" variant="secondary" disabled={l.busy} onClick={() => setDraft(undefined)}>
              Cancel
            </Button>
            <Button size="sm" variant="primary" disabled={l.busy || !valid} onClick={() => void save()}>
              Save change
            </Button>
          </div>
        </div>
      )}
      {l.terms.map((t) => (
        <div key={t.effectiveOn} className={`${styles.linkRow} ${styles.historyRow}`}>
          <span>
            {day(t.effectiveOn)}
            {t.base ? ' · start' : t.effectiveOn > today() ? ' · upcoming' : ''}
          </span>
          <span>
            {t.rate}% · {formatCurrency(t.amount)}
          </span>
          <span className={styles.rowActions}>
            <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => (t.base ? onEditStart() : begin(t))}>
              Edit
            </Button>
            {!t.base && (
              <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => void l.removeTerm(t.effectiveOn)}>
                Remove
              </Button>
            )}
          </span>
        </div>
      ))}
      {l.error && (
        <span role="alert">
          {l.error} <button onClick={l.refresh}>Refresh</button>
        </span>
      )}
    </section>
  );
}

/** The lender's outstanding principal next to the calculated one. */
export function LoanBalanceChecks({ links: l }: { links: LoanLinks }) {
  const [date, setDate] = useState('');
  const [amount, setAmount] = useState('');
  if (!l.ready) return null;
  const valid = isDay(date) && date >= l.start && date <= today() && isMoney(amount);
  const save = async () => {
    if (valid && (await l.saveCheck(date, Number(amount)))) {
      setDate('');
      setAmount('');
    }
  };
  return (
    <section className={styles.links} aria-label="Lender balance">
      <strong>Check with your lender</strong>
      <small>Enter the principal outstanding from a loan statement. This never changes your loan.</small>
      <div className={styles.linkRow}>
        <label>
          Statement date{' '}
          <input type="date" value={date} min={l.start} max={today()} onChange={(e) => setDate(e.target.value)} />
        </label>
        <label>
          Principal ₹ <input inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />
        </label>
        <Button size="sm" variant="secondary" disabled={l.busy || !valid} onClick={() => void save()}>
          Compare
        </Button>
      </div>
      {l.checks.map((c) => {
        const gap = c.calculated - c.outstanding;
        return (
          <div key={c.asOf} className={`${styles.linkRow} ${styles.historyRow}`}>
            <span>{day(c.asOf)}</span>
            <span>
              Lender {formatCurrency(c.outstanding)} · Pennywise {formatCurrency(c.calculated)}
            </span>
            <span className={styles.rowActions}>
              {Math.abs(gap) < 1 ? 'Matches' : `${formatCurrency(Math.abs(gap))} ${gap > 0 ? 'too high' : 'too low'}`}
              <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => void l.saveCheck(c.asOf, null)}>
                Remove
              </Button>
            </span>
          </div>
        );
      })}
      {l.checks.some((c) => Math.abs(c.calculated - c.outstanding) >= 1) && (
        <small>A gap usually means a missing rate change or prepayment, or a wrong start date or amount.</small>
      )}
    </section>
  );
}
