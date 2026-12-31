import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { CaretLeft, CaretRight } from '@phosphor-icons/react';
import { useAppDispatch } from '@/app/hooks';
import { Button } from '@/components/common';
import { Card } from '@/components/common/Card/Card';
import { fetchInflowAmount, refreshSelectedCategoryGroups } from '@/features/category/store/categorySlice';
import { apiClient } from '@/utils/api';
import { addMonths, getCurrentMonthKey, getLocaleDate, getSelectedMonthInHumanFormat, shortDay } from '@/utils/date.utils';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { Stat } from '../reports/components/ReportParts';
import {
  changeText,
  comparedLines,
  monthTotals,
  overspentLines,
  planned,
  type MonthDetail,
  type MonthLine,
  type MonthReview,
} from './monthReview';
import { useResource } from './useResource';
import styles from './Plan.module.css';

function Detail({ month, id }: { month: string; id: string }) {
  const { data, error } = useResource<MonthDetail>(`planning/months/${month}/categories/${id}`);
  if (!data) return <p className={styles.muted}>{error || 'Loading…'}</p>;
  return (
    <div className={styles.detail}>
      <ul>
        {data.changes.map((c, i) => (
          <li key={i} className={styles.row}>
            <span>
              {changeText(c)}{' '}
              <span className={styles.muted}>· {getLocaleDate(c.at, { day: 'numeric', month: 'short' }, ['en-IN'])}</span>
            </span>
            <span className={styles.amount}>
              {c.amount < 0 ? '−' : '+'}
              {formatCurrency(Math.abs(c.amount))}
            </span>
          </li>
        ))}
        {data.changes.length === 0 && <li className={styles.muted}>No recorded changes to what it was given.</li>}
      </ul>
      <ul>
        {data.transactions.map((t) => (
          <li key={t.id} className={styles.row}>
            <a href={`/transactions/${t.id}`}>
              {t.payee || t.account} <span className={styles.muted}>· {shortDay(t.date)}</span>
            </a>
            <span className={styles.amount}>{formatSignedCurrency(-t.amount)}</span>
          </li>
        ))}
        {data.transactions.length === 0 && <li className={styles.muted}>Nothing spent.</li>}
      </ul>
    </div>
  );
}

function PlanLine({ review, line, max }: { review: MonthReview; line: MonthLine; max: number }) {
  const [open, setOpen] = useState(false);
  const plan = planned(review, line);
  const over = line.spent - plan;
  const width = (value: number) => `${Math.min(100, (Math.max(value, 0) / max) * 100)}%`;
  return (
    <li>
      <button type="button" className={styles.lineButton} aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className={styles.row}>
          <span className={styles.name}>{line.name}</span>
          <span className={styles.amount}>
            {formatSignedCurrency(line.spent)} <span className={styles.muted}>of {formatCurrency(plan)}</span>
          </span>
        </span>
        <span className={styles.bar} title={`${formatSignedCurrency(line.spent)} spent, ${formatCurrency(plan)} planned`}>
          {over >= 1 && <span className={styles.barFill} style={{ width: width(line.spent), background: 'var(--pl-second)' }} />}
          <span className={styles.barFill} style={{ width: width(Math.min(line.spent, plan)) }} />
          {plan > 0 && <span className={styles.barMark} style={{ left: width(plan) }} />}
        </span>
        <span className={styles.muted}>
          {Math.abs(over) < 1 ? 'As planned' : `${formatCurrency(Math.abs(over))} ${over > 0 ? 'over' : 'under'} plan`}
          {review.hasPlan && Math.abs(line.final - line.original) >= 1 && ` · ended with ${formatSignedCurrency(line.final)}`}
          {Math.abs(line.opening) >= 1 && ` · ${formatSignedCurrency(line.opening)} carried in`}
        </span>
      </button>
      {open && <Detail month={review.month} id={line.id} />}
    </li>
  );
}

/** A month from its plan to its spending, and covering what ended below zero. */
export function MonthTab() {
  const dispatch = useAppDispatch();
  const current = getCurrentMonthKey();
  const [month, setMonth] = useState(() => addMonths(current, -1));
  const h = useResource<MonthReview>(`planning/months/${month}`);
  const r = h.data;
  const over = r ? overspentLines(r) : [];
  const lines = r ? comparedLines(r) : [];
  const totals = r && monthTotals(r);
  const max = r ? Math.max(1, ...r.lines.map((l) => Math.max(l.spent, planned(r, l)))) : 1;
  const cover = async (line: MonthLine) => {
    if (!line.cover) return;
    const move = { from: line.cover.from, to: line.id, month, amountMinor: Math.round(line.cover.amount * 100) };
    if (!(await h.run(() => apiClient.post('categories/move', move)))) return;
    dispatch(refreshSelectedCategoryGroups());
    dispatch(fetchInflowAmount());
  };
  return (
    <>
      <div className={styles.stepper}>
        <Button size="sm" variant="ghost" aria-label="Previous month" onClick={() => setMonth(addMonths(month, -1))}>
          <CaretLeft size={16} />
        </Button>
        <span>{getSelectedMonthInHumanFormat(month)}</span>
        <Button
          size="sm"
          variant="ghost"
          aria-label="Next month"
          disabled={month >= current}
          onClick={() => setMonth(addMonths(month, 1))}
        >
          <CaretRight size={16} />
        </Button>
      </div>
      {h.error && (
        <p role="alert" className={styles.error}>
          {h.error}
        </p>
      )}
      {!r && !h.error && <p className={styles.muted}>Loading…</p>}
      {r && totals && lines.length > 0 && (
        <div className={styles.stats}>
          <Stat
            label="Planned"
            value={totals.planned}
            detail={r.hasPlan ? `${formatCurrency(totals.final)} assigned in the end` : 'What was assigned. No original plan was saved'}
          />
          <Stat label="Spent" value={totals.spent} detail={totals.planned > 0 && totals.spent >= 0 ? `${Math.round((totals.spent / totals.planned) * 100)}% of the plan` : undefined} />
          <Stat
            label={totals.spent > totals.planned ? 'Over plan' : 'Under plan'}
            value={Math.abs(totals.spent - totals.planned)}
            detail={`${over.length} ${over.length === 1 ? 'category' : 'categories'} ended below zero`}
          />
        </div>
      )}
      {over.length > 0 && (
        <Card title="Ended below zero">
          <p className={styles.muted}>
            Cover these, or leave them. What’s left carries into the same category next month and isn’t taken from Ready to
            Assign as well.
          </p>
          <ul className={styles.list}>
            {over.map((l) => (
              <li key={l.id} className={styles.row}>
                <span className={styles.stack}>
                  <span className={styles.name}>{l.name}</span>
                  <span className={styles.muted}>
                    {l.cover
                      ? `${formatCurrency(l.cover.amount)} from ${l.cover.name} would leave it ${formatCurrency(l.cover.leaves)}`
                      : 'No category has money to spare.'}
                  </span>
                </span>
                <span className={styles.end}>
                  <span className={styles.bad}>{formatSignedCurrency(l.closing)}</span>
                  {l.cover && (
                    <EditOnly><Button size="sm" variant="soft" disabled={h.busy} onClick={() => void cover(l)}>
                      Cover
                    </Button></EditOnly>
                  )}
                </span>
              </li>
            ))}
          </ul>
          {month < current && (
            <div>
              <EditOnly><Button
                size="sm"
                variant="secondary"
                disabled={h.busy || !!r?.reviewedAt}
                onClick={() => void h.run(() => apiClient.put(`planning/months/${month}/reviewed`, {}))}
              >
                {r?.reviewedAt ? 'Reviewed' : 'Leave the rest and finish'}
              </Button></EditOnly>
            </div>
          )}
        </Card>
      )}
      {r && lines.length > 0 && (
        <Card title="Plan and spending">
          <div className={styles.legend}>
            <span>
              <i style={{ background: 'var(--pl-line)' }} />
              Within plan
            </span>
            <span>
              <i style={{ background: 'var(--pl-second)' }} />
              Over plan
            </span>
            <span>
              <i className={styles.mark} style={{ background: 'var(--color-text)' }} />
              The plan
            </span>
          </div>
          <ul className={styles.list}>
            {lines.map((l) => (
              <PlanLine key={l.id} review={r} line={l} max={max} />
            ))}
          </ul>
        </Card>
      )}
      {r && lines.length === 0 && <p className={styles.muted}>Nothing was assigned or spent in this month.</p>}
    </>
  );
}
