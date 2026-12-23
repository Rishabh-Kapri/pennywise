import { useState } from 'react';
import { Button, Field, Input } from '@/components/common';
import { Card } from '@/components/common/Card/Card';
import { formatBudgetAmount } from '@/utils/format';
import {
  changeShare,
  reviewReason,
  splitOf,
  type LoanDecision,
  type LoanLinks,
  type LoanReview,
} from '../useLoanLinks';
import { PrepaymentForm } from './Prepayments';
import styles from './LoanOverview.module.css';

const day = (value: string, year = true) =>
  new Date(value + 'T00:00:00').toLocaleDateString('en-IN', {
    day: 'numeric',
    month: 'short',
    ...(year ? { year: 'numeric' } : {}),
  });
const keyOf = (r: LoanReview) => r.payments[0].id;
const count = (n: number) => `${n} ${n === 1 ? 'payment' : 'payments'}`;

/** Combined payments that match no EMI total. Payments of one amount share one answer. */
export function LoanReviews({ links: l }: { links: LoanLinks }) {
  const [edited, setEdited] = useState<Record<string, Record<string, string>>>({});
  const [kept, setKept] = useState<Record<string, boolean>>({});
  const extra = l.prepayable.find((p) => p.review && p.id === l.prepaying);
  if (extra)
    return (
      <Card title="Mark a prepayment">
        <PrepaymentForm key={extra.id} links={l} payment={extra} options={[extra]} />
      </Card>
    );
  if (!l.reviews.length) return null;
  const sharesOf = (r: LoanReview) =>
    edited[keyOf(r)] ?? Object.fromEntries(r.parts.map((x) => [x.accountId, String(x.amount)]));
  const continues = (r: LoanReview) => r.canContinue && (kept[keyOf(r)] ?? r.payments.length > 1);
  const decide = (r: LoanReview): LoanDecision | undefined => {
    const parts = splitOf(r, sharesOf(r));
    return parts && { sourceId: r.sourceId, parts, payments: r.payments, continue: continues(r) };
  };
  const decisions = l.reviews.map(decide);
  const total = l.reviews.reduce((sum, r) => sum + r.payments.length, 0);
  const save = (chosen: (LoanDecision | undefined)[]) => {
    const ready = chosen.filter((d) => d !== undefined);
    if (ready.length === chosen.length) void l.confirmReviews(ready);
  };
  return (
    <Card
      title="Payments to check"
      actions={
        l.reviews.length > 1 && (
          <Button
            size="sm"
            variant="primary"
            disabled={l.busy || decisions.some((d) => !d)}
            onClick={() => save(decisions)}
          >
            Confirm all {total}
          </Button>
        )
      }
    >
      <p className={styles.muted} role="status">
        {count(total)} {total === 1 ? "isn't" : "aren't"} counted in your loan balances until you confirm the split.
      </p>
      <ul className={styles.reviews}>
        {l.reviews.map((r, i) => {
          const key = keyOf(r);
          const shares = sharesOf(r);
          const first = r.payments[0].date;
          const last = r.payments[r.payments.length - 1].date;
          const many = r.payments.length > 1;
          return (
            <li key={key} aria-label={`${count(r.payments.length)} of ${formatBudgetAmount(r.total)}`}>
              <div className={styles.reviewHead}>
                <span className={styles.reviewAmount}>{formatBudgetAmount(r.total)}</span>
                <span>
                  {many
                    ? `${count(r.payments.length)}, ${day(first, first.slice(0, 4) !== last.slice(0, 4))} to ${day(last)}`
                    : day(first)}
                </span>
                <span className={styles.muted}>{reviewReason(r)}</span>
              </div>
              <div className={styles.reviewSplit}>
                {r.parts.map((x) => (
                  <Field key={x.accountId} label={`${l.name(x.accountId)} (₹)`}>
                    {(id) => (
                      <Input
                        id={id}
                        inputMode="decimal"
                        value={shares[x.accountId]}
                        onChange={(e) =>
                          setEdited({ ...edited, [key]: changeShare(r, shares, x.accountId, e.target.value) })
                        }
                      />
                    )}
                  </Field>
                ))}
              </div>
              {!decisions[i] && <p className={styles.bad}>The shares must add up to {formatBudgetAmount(r.total)}.</p>}
              {r.canContinue && (
                <label className={styles.check}>
                  <input
                    type="checkbox"
                    checked={continues(r)}
                    onChange={(e) => setKept({ ...kept, [key]: e.target.checked })}
                  />
                  Use these as the EMIs from {day(first)}, so later payments don't need checking
                </label>
              )}
              <div className={styles.reviewActions}>
                <Button
                  size="sm"
                  variant={l.reviews.length > 1 ? 'secondary' : 'primary'}
                  disabled={l.busy || !decisions[i]}
                  onClick={() => save([decisions[i]])}
                >
                  {many ? `Confirm ${r.payments.length}` : 'Confirm'}
                </Button>
                {!many && r.reason !== 'interest' && (
                  <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => l.setPrepaying(key)}>
                    It's a prepayment
                  </Button>
                )}
                {many && (
                  <details className={styles.dates}>
                    <summary>One of these is different</summary>
                    <ul>
                      {r.payments.map((p) => (
                        <li key={p.id} className={styles.linkRow}>
                          {day(p.date)}
                          <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => l.setPrepaying(p.id)}>
                            It's a prepayment
                          </Button>
                        </li>
                      ))}
                    </ul>
                    <p className={styles.muted}>To split one differently, use Adjust under Combined EMI.</p>
                  </details>
                )}
              </div>
            </li>
          );
        })}
      </ul>
      {l.error && (
        <p role="alert" className={styles.bad}>
          {l.error}
        </p>
      )}
    </Card>
  );
}
