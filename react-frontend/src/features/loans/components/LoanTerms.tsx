import { EditOnly } from '../../sharing/EditOnly';
import { useState } from 'react';
import { PencilSimpleIcon, TrashIcon } from '@phosphor-icons/react';
import { Button, Field, Input } from '@/components/common';
import { Card } from '@/components/common/Card/Card';
import { useAppDispatch } from '@/app/hooks';
import { toast } from '@/utils';
import { formatBudgetAmount, formatCurrency } from '@/utils/format';
import { day } from '../day';
import { updateLoanMetadata } from '../store/loanSlice';
import {
  checkMatches,
  isDay,
  isMoney,
  isRate,
  otherCycleFits,
  today,
  type LoanLinks,
  type LoanTerm,
} from '../useLoanLinks';
import styles from './LoanOverview.module.css';

/** Rate and EMI from the loan's first day. */
export function LoanTerms({ links: l, onEditStart }: { links: LoanLinks; onEditStart: () => void }) {
  const [draft, setDraft] = useState<{ date: string; rate: string; amount: string; existing: boolean }>();
  if (!l.ready) return l.error ? <Button onClick={l.refresh}>{l.error} Retry</Button> : null;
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
    <Card
      title="Rate and EMI history"
      actions={
        !draft && (
          <EditOnly><Button size="sm" variant="secondary" onClick={() => begin()}>
            Add a change
          </Button></EditOnly>
        )
      }
    >
      {draft && (
        <div className={styles.box}>
          <div className={styles.fields}>
            <Field label="Effective from">
              {(id) => (
                <Input
                  id={id}
                  type="date"
                  value={draft.date}
                  disabled={draft.existing}
                  onChange={(e) => setDraft({ ...draft, date: e.target.value })}
                />
              )}
            </Field>
            <Field label="Annual rate %">
              {(id) => (
                <Input
                  id={id}
                  inputMode="decimal"
                  value={draft.rate}
                  onChange={(e) => setDraft({ ...draft, rate: e.target.value })}
                />
              )}
            </Field>
            <Field label="EMI ₹">
              {(id) => (
                <Input
                  id={id}
                  inputMode="decimal"
                  value={draft.amount}
                  onChange={(e) => setDraft({ ...draft, amount: e.target.value })}
                />
              )}
            </Field>
          </div>
          <p className={styles.muted}>
            {draft.date <= l.start
              ? `Choose a date after the loan started on ${day(l.start)}. Use Edit for the first rate.`
              : replaces
                ? 'This replaces the change already on this date.'
                : 'Earlier months keep their rate. If the lender changed only the rate, leave the EMI as it is.'}
          </p>
          <div className={styles.formActions}>
            <Button size="sm" variant="primary" disabled={l.busy || !valid} onClick={() => void save()}>
              Save change
            </Button>
            <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => setDraft(undefined)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
      <table className={styles.table}>
        <thead>
          <tr>
            <th>From</th>
            <th className={styles.num}>Rate</th>
            <th className={styles.num}>EMI</th>
            <th aria-label="Actions" />
          </tr>
        </thead>
        <tbody>
          {l.terms.map((t) => (
            <tr key={t.effectiveOn}>
              <td>
                {day(t.effectiveOn)}
                {(t.base || t.effectiveOn > today()) && (
                  <span className={styles.sub}>{t.base ? 'Start of the loan' : 'Upcoming'}</span>
                )}
              </td>
              <td className={styles.num}>{t.rate}%</td>
              <td className={styles.num}>{formatBudgetAmount(t.amount)}</td>
              <td className={styles.tools}>
                <EditOnly><Button
                  size="sm"
                  variant="ghost"
                  iconOnly
                  aria-label="Edit"
                  disabled={l.busy}
                  onClick={() => (t.base ? onEditStart() : begin(t))}
                >
                  <PencilSimpleIcon size={16} />
                </Button></EditOnly>
                {!t.base && (
                  <EditOnly><Button
                    size="sm"
                    variant="ghost"
                    iconOnly
                    aria-label="Remove"
                    disabled={l.busy}
                    onClick={() => void l.removeTerm(t.effectiveOn)}
                  >
                    <TrashIcon size={16} />
                  </Button></EditOnly>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {l.error && (
        <p role="alert" className={styles.bad}>
          {l.error}{' '}
          <Button variant="link" onClick={l.refresh}>
            Refresh
          </Button>
        </p>
      )}
    </Card>
  );
}

/** The lender's outstanding principal next to the calculated one. */
export function LoanBalanceChecks({ links: l }: { links: LoanLinks }) {
  const dispatch = useAppDispatch();
  const [date, setDate] = useState('');
  const [amount, setAmount] = useState('');
  const [switching, setSwitching] = useState(false);
  if (!l.ready) return null;
  const valid = isDay(date) && date >= l.start && date <= today() && isMoney(amount);
  const save = async () => {
    if (valid && (await l.saveCheck(date, Number(amount)))) {
      setDate('');
      setAmount('');
    }
  };
  const fits = l.checks.some(otherCycleFits);
  // Loans paid with one debit have the same lender.
  const loans = l.plan?.parts.map((x) => x.accountId) ?? [l.id];
  const switchCycle = async () => {
    setSwitching(true);
    try {
      for (const accountId of loans)
        await dispatch(updateLoanMetadata({ accountId, updates: { interestByMonth: !l.interestByMonth } })).unwrap();
    } catch {
      toast.error("Couldn't change how interest is counted");
    } finally {
      setSwitching(false);
    }
  };
  return (
    <Card title="Check with your lender">
      <p className={styles.muted}>
        Enter the principal outstanding from a loan statement. Comparing never changes your loan.
      </p>
      <EditOnly><form
        className={styles.compare}
        onSubmit={(e) => {
          e.preventDefault();
          void save();
        }}
      >
        <Field label="Statement date">
          {(id) => (
            <Input
              id={id}
              type="date"
              value={date}
              min={l.start}
              max={today()}
              onChange={(e) => setDate(e.target.value)}
            />
          )}
        </Field>
        <Field label="Principal ₹">
          {(id) => <Input id={id} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />}
        </Field>
        <Button type="submit" variant="secondary" disabled={l.busy || !valid}>
          Compare
        </Button>
      </form></EditOnly>
      {l.checks.length > 0 && (
        <table className={styles.table}>
          <thead>
            <tr>
              <th>Date</th>
              <th className={styles.num}>Lender</th>
              <th className={styles.num}>Pennywise</th>
              <th aria-label="Actions" />
            </tr>
          </thead>
          <tbody>
            {l.checks.map((c) => {
              const gap = c.calculated - c.outstanding;
              const ok = checkMatches(gap);
              return (
                <tr key={c.asOf}>
                  <td>
                    {day(c.asOf)}
                    <span className={ok ? styles.good : styles.warn}>
                      {ok ? 'Matches' : `${formatCurrency(Math.abs(gap))} ${gap > 0 ? 'too high' : 'too low'}`}
                    </span>
                  </td>
                  <td className={styles.num}>{formatCurrency(c.outstanding)}</td>
                  <td className={styles.num}>{formatCurrency(c.calculated)}</td>
                  <td className={styles.tools}>
                    <EditOnly><Button
                      size="sm"
                      variant="ghost"
                      iconOnly
                      aria-label="Remove"
                      disabled={l.busy}
                      onClick={() => void l.saveCheck(c.asOf, null)}
                    >
                      <TrashIcon size={16} />
                    </Button></EditOnly>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
      {fits ? (
        <div className={styles.box}>
          <p>
            {l.interestByMonth
              ? 'Your lender seems to count interest from one EMI date to the next. Counting it that way matches.'
              : 'Your lender seems to charge interest for each calendar month, whatever day the EMI is paid. Counting it that way matches.'}
          </p>
          <div className={styles.formActions}>
            <EditOnly><Button size="sm" variant="primary" disabled={switching} onClick={() => void switchCycle()}>
              Count it that way
            </Button></EditOnly>
            {loans.length > 1 && <span className={styles.muted}>For {loans.map(l.name).join(' and ')}</span>}
          </div>
        </div>
      ) : (
        l.checks.some((c) => !checkMatches(c.calculated - c.outstanding)) && (
          <p className={styles.muted}>
            A gap usually means a missing rate change or prepayment, or a wrong start date or amount.
          </p>
        )
      )}
    </Card>
  );
}
