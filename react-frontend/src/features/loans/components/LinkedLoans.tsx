import { Button } from '@/components/common';
import { formatCurrency } from '@/utils/format';
import type { useLoanLinks } from '../useLoanLinks';
import styles from './LoanOverview.module.css';

export function LinkedLoans({ links: l }: { links: ReturnType<typeof useLoanLinks> }) {
  if (!l.ready) return l.error ? <button onClick={l.refresh}>{l.error} Retry</button> : null;
  const reviews = l.payments.filter((p) => p.review);
  if (!l.plans.length && !l.choices.length) return <small>Add a second loan account to split a combined EMI.</small>;
  return (
    <section className={styles.links}>
      <div className={styles.linkRow}>
        <strong>Combined EMI</strong>
        {!l.draft.length && (
          <Button size="sm" variant="secondary" onClick={() => l.begin(l.plans[0])}>
            {l.plans.length ? 'Change terms' : 'Link another loan'}
          </Button>
        )}
      </div>
      <small>Record the full transfer once to {l.name(l.source)}. The split affects principal and interest only.{l.plans.length > 0 && ' Editing a loan changes its rate and payment only before the first schedule.'}</small>
      {l.plans.length > 0 && (
        <details>
          <summary>Payment schedule · {l.plans.length} {l.plans.length === 1 ? 'version' : 'versions'}</summary>
          {l.plans.map((p) => (
            <div className={styles.linkRow} key={p.effectiveOn}>
              <span>From {p.effectiveOn}</span>
              {p.parts.map((x) => (
                <span key={x.accountId}>
                  {l.name(x.accountId)} · {formatCurrency(x.amount)} at {x.rate}%
                </span>
              ))}
              <Button size="sm" variant="secondary" onClick={() => l.begin(p)}>
                Correct
              </Button>
            </div>
          ))}
        </details>
      )}
      {!!reviews.length && (
        <strong role="status">{reviews.length} {reviews.length === 1 ? 'payment' : 'payments'} excluded from loan balances until reviewed.</strong>
      )}
      {l.draft.length > 0 && (
        <div className={styles.links}>
          <strong>{l.payment ? `Split ${formatCurrency(l.payment.total)} on ${l.date}` : 'Recurring amounts'}</strong>
          {!l.payment && (
            <label>
              Effective from <input type="date" value={l.date} onChange={(e) => l.setDate(e.target.value)} />
            </label>
          )}
          {l.draft.map((p, i) => (
            <div key={i} className={styles.linkRow}>
              {!l.plans.length && i === 1 ? (
                <select
                  aria-label="Second loan"
                  value={p.accountId}
                  onChange={(e) => l.change(i, 'accountId', e.target.value)}
                >
                  {l.choices.map((k) => (
                    <option key={k} value={k}>
                      {l.name(k)}
                    </option>
                  ))}
                </select>
              ) : (
                <span>{l.name(p.accountId)}</span>
              )}
              <label>
                Amount ₹{' '}
                <input inputMode="decimal" value={p.amount} onChange={(e) => l.change(i, 'amount', e.target.value)} />
              </label>
              {!l.payment && (
                <label>
                  Annual rate %{' '}
                  <input inputMode="decimal" value={p.rate} onChange={(e) => l.change(i, 'rate', e.target.value)} />
                </label>
              )}
            </div>
          ))}
          <small>
            Total {formatCurrency(l.total)} ·{' '}
            {l.payment
              ? 'Must equal this payment. Future amounts stay unchanged.'
              : l.plans.some((p) => p.effectiveOn === l.date)
                ? 'Replaces the schedule on this date. Choose a later date to keep earlier terms.'
                : 'Choose a date on or after both loans started.'}
          </small>
          <div className={styles.linkRow}>
            <Button size="sm" variant="secondary" disabled={l.busy} onClick={l.cancel}>
              Cancel
            </Button>
            <Button size="sm" variant="primary" disabled={l.busy || !l.valid} onClick={() => void l.save()}>
              {l.payment ? 'Save this payment' : 'Save schedule'}
            </Button>
          </div>
        </div>
      )}
      {l.error && (
        <span role="alert">
          {l.error} <button onClick={l.refresh}>Refresh</button>
        </span>
      )}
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
              <Button size="sm" variant="secondary" disabled={!!l.draft.length} onClick={() => l.begin(undefined, p)}>
                {p.review ? 'Review' : 'Adjust'}
              </Button>
            </div>
          ))}
        </details>
      )}
    </section>
  );
}
