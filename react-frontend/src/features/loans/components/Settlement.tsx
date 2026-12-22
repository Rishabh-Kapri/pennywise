import { useEffect, useState } from 'react';
import { Button } from '@/components/common';
import { formatCurrency } from '@/utils/format';
import { isDay, isMoney, today, type LoanLinks, type LoanQuote } from '../useLoanLinks';
import styles from './LoanOverview.module.css';

const day = (value: string) =>
  new Date(value + 'T00:00:00').toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' });

const difference = (calculated: number, lender: number) => {
  const gap = calculated - lender;
  return Math.abs(gap) < 1
    ? 'This matches Pennywise.'
    : `Pennywise had ${formatCurrency(calculated)}, ${formatCurrency(Math.abs(gap))} ${gap > 0 ? 'more' : 'less'} than your lender.`;
};

/** Closes a loan on the lender's figures. */
export function SettleLoan({ links: l, onSettled }: { links: LoanLinks; onSettled: () => void }) {
  const [open, setOpen] = useState(false);
  const [date, setDate] = useState(today);
  const [amounts, setAmounts] = useState({ principal: '', interest: '', charges: '' });
  const [reference, setReference] = useState('');
  const [payment, setPayment] = useState('');
  const [quote, setQuote] = useState<LoanQuote | null>();
  const load = l.quote;
  const dated = isDay(date) && date >= l.start && date <= today();
  useEffect(() => {
    if (!open || !dated) return;
    let live = true;
    load(l.id, date)
      .then((q) => live && setQuote(q))
      .catch(() => live && setQuote(null));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- load is a new function each render
  }, [open, dated, date, l.id]);
  if (!l.ready) return null;
  const optional = (v: string) => v === '' || isMoney(v);
  const valid = dated && isMoney(amounts.principal) && optional(amounts.interest) && optional(amounts.charges);
  const total = Number(amounts.principal) + Number(amounts.interest) + Number(amounts.charges);
  const payments = l.prepayable.filter((p) => !p.review);
  const save = async () => {
    const saved = await l.settle({
      settledOn: date,
      principal: Number(amounts.principal),
      interest: Number(amounts.interest),
      charges: Number(amounts.charges),
      reference,
      ...(payment ? { paymentId: payment } : {}),
    });
    if (saved) onSettled();
  };
  const field = (key: keyof typeof amounts, label: string) => (
    <label>
      {label} ₹{' '}
      <input
        inputMode="decimal"
        value={amounts[key]}
        onChange={(e) => setAmounts({ ...amounts, [key]: e.target.value })}
      />
    </label>
  );
  return (
    <section className={styles.links} aria-label="Settlement">
      <div className={styles.linkRow}>
        <strong>Settle this loan</strong>
        {!open && (
          <Button size="sm" variant="secondary" onClick={() => setOpen(true)}>
            Settle
          </Button>
        )}
      </div>
      <small>Close the loan once your lender confirms it's paid off. Its history stays, and you can reopen it.</small>
      {open && (
        <>
          <div className={styles.linkRow}>
            <label>
              Settled on{' '}
              <input type="date" value={date} min={l.start} max={today()} onChange={(e) => setDate(e.target.value)} />
            </label>
            {field('principal', 'Principal')}
          </div>
          <div className={styles.linkRow}>
            {field('interest', 'Interest')}
            {field('charges', 'Charges')}
          </div>
          <div className={styles.linkRow}>
            <label>
              Lender reference{' '}
              <input
                className={styles.notes}
                maxLength={100}
                value={reference}
                onChange={(e) => setReference(e.target.value)}
              />
            </label>
            {!!payments.length && (
              <label>
                Final payment{' '}
                <select className={styles.wide} value={payment} onChange={(e) => setPayment(e.target.value)}>
                  <option value="">None, or not recorded</option>
                  {payments.map((p) => (
                    <option key={p.id} value={p.id}>
                      {day(p.date)} · {formatCurrency(p.amount)}
                    </option>
                  ))}
                </select>
              </label>
            )}
          </div>
          <small>
            {!dated
              ? 'Choose a date between the start of the loan and today.'
              : !valid
                ? "Enter the principal from your lender's closing statement. Interest and charges are optional."
                : `Total ${formatCurrency(total)}. ${quote ? difference(quote.balance, Number(amounts.principal)) + ' ' : ''}The balance becomes zero${l.plan ? ' and the combined EMI ends' : ''}.`}
          </small>
          <div className={styles.linkRow}>
            <Button size="sm" variant="secondary" disabled={l.busy} onClick={() => setOpen(false)}>
              Cancel
            </Button>
            <Button size="sm" variant="primary" disabled={l.busy || !valid} onClick={() => void save()}>
              Settle loan
            </Button>
          </div>
          {l.error && <span role="alert">{l.error}</span>}
        </>
      )}
    </section>
  );
}

export function SettlementDetails({ links: l, onReopened }: { links: LoanLinks; onReopened: () => void }) {
  const s = l.settlement;
  if (!l.ready) return null;
  return (
    <section className={styles.links} aria-label="Settlement">
      <strong>{s ? `Settled on ${day(s.settledOn)}` : 'Closed'}</strong>
      {!s && <small>This loan was closed without settlement details. Reopen it from Accounts.</small>}
      {s && (
        <>
          {(
            [
              ['Principal', formatCurrency(s.principal)],
              ['Interest', formatCurrency(s.interest)],
              ['Charges', formatCurrency(s.charges)],
              ...(s.reference ? [['Lender reference', s.reference]] : []),
            ] as [string, string][]
          ).map(([label, value]) => (
            <div key={label} className={styles.linkRow}>
              <span>{label}</span>
              <span>{value}</span>
            </div>
          ))}
          <small>{difference(s.calculated, s.principal)}</small>
          <div className={styles.linkRow}>
            <span />
            <Button
              size="sm"
              variant="secondary"
              disabled={l.busy}
              onClick={async () => {
                if (await l.reopen()) onReopened();
              }}
            >
              Reopen loan
            </Button>
          </div>
        </>
      )}
      {l.error && <span role="alert">{l.error}</span>}
    </section>
  );
}
