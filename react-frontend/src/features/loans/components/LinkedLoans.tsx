import { useState } from 'react';
import { Button } from '@/components/common';
import { formatCurrency } from '@/utils/format';
import { isDay, isMoney, today, type LoanLinks, type LoanPaymentEntry } from '../useLoanLinks';
import { PrepaymentForm } from './Prepayments';
import styles from './LoanOverview.module.css';

/** Loans that share one bank payment. Each loan's share is its own EMI on that date. */
export function LinkedLoans({ links: l }: { links: LoanLinks }) {
  const [draft, setDraft] = useState<{ ids: string[]; date: string }>();
  const [ending, setEnding] = useState<string>();
  const [entry, setEntry] = useState<LoanPaymentEntry>();
  const [amounts, setAmounts] = useState<Record<string, string>>({});
  if (!l.ready || (!l.plan && !l.choices.length && !l.payments.length)) return null;
  const extra = l.prepayable.find((p) => p.review && p.id === l.prepaying);
  const reviews = l.payments.filter((p) => p.review);
  const begin = () => {
    const ids = l.plan?.parts.map((p) => p.accountId) ?? [l.id, l.choices[0]];
    setDraft({ ids, date: l.plan?.effectiveOn ?? l.linkableFrom(ids) });
  };
  const share = (k: string) => (draft ? l.termOn(k, draft.date) : undefined);
  const shared = draft?.ids.reduce((sum, k) => sum + (share(k)?.amount ?? 0), 0) ?? 0;
  const canLink = !!draft && isDay(draft.date) && draft.ids.every(share) && draft.date >= l.linkableFrom(draft.ids);
  const review = (p: LoanPaymentEntry) => {
    setEntry(p);
    setAmounts(
      Object.fromEntries(
        p.parts.map((x) => [x.accountId, String(p.review ? (l.termOn(x.accountId, p.date)?.amount ?? 0) : x.amount)]),
      ),
    );
  };
  const total = Object.values(amounts).reduce((sum, v) => sum + Math.round(Number(v) * 100), 0);
  const canEnd = !!ending && !!l.plan && isDay(ending) && ending >= l.plan.effectiveOn;
  const saveEnd = async () => {
    if (ending && (await l.unlink(ending))) setEnding(undefined);
  };
  const canSplit = !!entry && Object.values(amounts).every(isMoney) && total === Math.round(entry.total * 100);

  return (
    <section className={styles.links} aria-label="Combined EMI">
      <div className={styles.linkRow}>
        <strong>Combined EMI</strong>
        {l.plan && !draft && !entry && !extra && ending === undefined && (
          <Button size="sm" variant="ghost" onClick={() => setEnding(today())}>
            Stop combining
          </Button>
        )}
        {(l.plan || !!l.choices.length) && !draft && !entry && !extra && ending === undefined && (
          <Button size="sm" variant="secondary" onClick={begin}>
            {l.plan ? 'Start earlier' : 'Link another loan'}
          </Button>
        )}
      </div>
      <small>
        {l.plan
          ? `One payment to ${l.name(l.source)} has covered these loans since ${l.plan.effectiveOn}. Each loan's share is its EMI on that date.`
          : `If one bank payment covers two loans, link them and record it once to ${l.name(l.id)}.`}
      </small>
      {!draft &&
        l.plan?.parts.map((x) => (
          <div key={x.accountId} className={styles.linkRow}>
            <span>{l.name(x.accountId)}</span>
            <span>{formatCurrency(x.amount)} a month</span>
          </div>
        ))}
      {!!reviews.length && (
        <strong role="status">
          {reviews.length} {reviews.length === 1 ? 'payment' : 'payments'} excluded from loan balances until reviewed.
        </strong>
      )}
      {ending !== undefined && (
        <div className={styles.links}>
          <label>
            Paid separately from{' '}
            <input type="date" value={ending} onChange={(e) => setEnding(e.target.value)} />
          </label>
          <small>
            Earlier payments keep their split. From this day, a payment to {l.name(l.source)} counts only toward that
            loan. You can link them again later.
          </small>
          <div className={styles.linkRow}>
            <Button size="sm" variant="secondary" disabled={l.busy} onClick={() => setEnding(undefined)}>
              Cancel
            </Button>
            <Button size="sm" variant="primary" disabled={l.busy || !canEnd} onClick={() => void saveEnd()}>
              Unlink loans
            </Button>
          </div>
        </div>
      )}
      {draft && (
        <div className={styles.links}>
          <div className={styles.linkRow}>
            {!l.plan && (
              <label>
                Second loan{' '}
                <select
                  value={draft.ids[1]}
                  onChange={(e) => {
                    const ids = [l.id, e.target.value];
                    setDraft({ ids, date: l.linkableFrom(ids) });
                  }}
                >
                  {l.choices.map((k) => (
                    <option key={k} value={k}>
                      {l.name(k)}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <label>
              First combined payment{' '}
              <input type="date" value={draft.date} onChange={(e) => setDraft({ ...draft, date: e.target.value })} />
            </label>
          </div>
          <small>
            {canLink
              ? `On that date: ${draft.ids.map((k) => `${l.name(k)} ${formatCurrency(share(k)?.amount ?? 0)}`).join(' + ')} = ${formatCurrency(shared)}. Change a share in that loan's rate and EMI history.`
              : `Choose a date on or after ${l.linkableFrom(draft.ids)}.`}
          </small>
          <div className={styles.linkRow}>
            <Button size="sm" variant="secondary" disabled={l.busy} onClick={() => setDraft(undefined)}>
              Cancel
            </Button>
            <Button
              size="sm"
              variant="primary"
              disabled={l.busy || !canLink}
              onClick={async () => {
                if (await l.link(draft.ids, draft.date)) setDraft(undefined);
              }}
            >
              {l.plan ? 'Save date' : 'Link loans'}
            </Button>
          </div>
        </div>
      )}
      {entry && (
        <div className={styles.links}>
          <strong>
            Split {formatCurrency(entry.total)} on {entry.date}
          </strong>
          {entry.parts.map((x) => (
            <div key={x.accountId} className={styles.linkRow}>
              <span>{l.name(x.accountId)}</span>
              <label>
                Amount ₹{' '}
                <input
                  inputMode="decimal"
                  value={amounts[x.accountId] ?? ''}
                  onChange={(e) => setAmounts({ ...amounts, [x.accountId]: e.target.value })}
                />
              </label>
            </div>
          ))}
          <small>Total {formatCurrency(total / 100)}. It must equal this payment. Other payments stay unchanged.</small>
          <div className={styles.linkRow}>
            <Button size="sm" variant="secondary" disabled={l.busy} onClick={() => setEntry(undefined)}>
              Cancel
            </Button>
            <Button
              size="sm"
              variant="primary"
              disabled={l.busy || !canSplit}
              onClick={async () => {
                const parts = entry.parts.map((x) => ({
                  accountId: x.accountId,
                  amount: Number(amounts[x.accountId]),
                }));
                if (await l.allocate(entry, parts)) setEntry(undefined);
              }}
            >
              Save this payment
            </Button>
          </div>
        </div>
      )}
      {extra && <PrepaymentForm key={extra.id} links={l} payment={extra} options={[extra]} />}
      {!!l.payments.length && (
        <details open={!!reviews.length}>
          <summary>Payments · {l.payments.length}</summary>
          {l.payments.map((p) => (
            <div key={p.id} className={styles.linkRow}>
              <span>
                {p.date} · {formatCurrency(p.total)}
              </span>
              <small>
                {p.review
                  ? 'Needs review'
                  : p.parts.map((x) => l.name(x.accountId) + ' ' + formatCurrency(x.amount)).join(' · ')}
              </small>
              <Button size="sm" variant="secondary" disabled={!!entry || !!draft || !!extra} onClick={() => review(p)}>
                {p.review ? 'Review' : 'Adjust'}
              </Button>
              {p.review && (
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={!!entry || !!draft || !!extra}
                  onClick={() => l.setPrepaying(p.id)}
                >
                  It's a prepayment
                </Button>
              )}
            </div>
          ))}
        </details>
      )}
    </section>
  );
}
