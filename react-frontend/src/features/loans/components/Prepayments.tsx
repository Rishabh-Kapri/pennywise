import { EditOnly } from '../../sharing/EditOnly';
import { useEffect, useState } from 'react';
import { PencilSimpleIcon, TrashIcon } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { formatBudgetAmount, formatCurrency } from '@/utils/format';
import {
  isDay,
  isMoney,
  lowerEmi,
  monthsSaved,
  type LoanLinks,
  type LoanPosting,
  type LoanQuote,
} from '../useLoanLinks';
import { Card } from '@/components/common/Card/Card';
import { day } from '../day';
import styles from './LoanOverview.module.css';

/** Extra payments to principal, and whether each shortens the loan or lowers its EMI. */
export function Prepayments({ links: l }: { links: LoanLinks }) {
  if (!l.ready) return null;
  // Combined payments under review are marked where they're reviewed.
  const payments = l.prepayable.filter((p) => !p.review);
  const open = payments.find((p) => p.id === l.prepaying);
  const marked = payments.filter((p) => p.prepaid > 0);
  const suggested = payments.filter((p) => !p.prepaid && p.suggested > 0);
  const unmarked = payments.filter((p) => !p.prepaid);
  return (
    <Card
      title="Prepayments"
      actions={
        !open &&
        !!unmarked.length && (
          <EditOnly><Button size="sm" variant="secondary" onClick={() => l.setPrepaying((suggested[0] ?? unmarked[0]).id)}>
            Mark a payment
          </Button></EditOnly>
        )
      }
    >
      <p className={styles.muted}>
        {payments.length
          ? 'A prepayment reduces principal from the day you paid it. Unmarked payments count on the EMI date.'
          : `Record the payment as a transfer to ${l.name(l.id)} first, then mark it here.`}
      </p>
      {open && <EditOnly><PrepaymentForm key={open.id} links={l} payment={open} options={open.prepaid ? [open] : unmarked} /></EditOnly>}
      {!open && marked.length + suggested.length > 0 && (
        <table className={styles.table}>
          <tbody>
            {marked.map((p) => (
              <tr key={p.id}>
                <td>
                  {day(p.date)}
                  <span className={styles.sub}>
                    {p.effect === 'emi' && p.emiFrom
                      ? `EMI ${formatBudgetAmount(p.emi ?? 0)} from ${day(p.emiFrom)}`
                      : 'Shorter term'}
                  </span>
                </td>
                <td className={styles.num}>{formatBudgetAmount(p.prepaid)}</td>
                <td className={styles.tools}>
                  <EditOnly><Button
                    size="sm"
                    variant="ghost"
                    iconOnly
                    aria-label="Edit"
                    disabled={l.busy}
                    onClick={() => l.setPrepaying(p.id)}
                  >
                    <PencilSimpleIcon size={16} />
                  </Button></EditOnly>
                  <EditOnly><Button
                    size="sm"
                    variant="ghost"
                    iconOnly
                    aria-label="Unmark"
                    disabled={l.busy}
                    onClick={() => void l.removePrepayment(p)}
                  >
                    <TrashIcon size={16} />
                  </Button></EditOnly>
                </td>
              </tr>
            ))}
            {suggested.map((p) => (
              <tr key={p.id}>
                <td>
                  {day(p.date)}
                  <span className={styles.sub}>Looks like an extra payment</span>
                </td>
                <td className={styles.num}>{formatBudgetAmount(p.amount)}</td>
                <td className={styles.tools}>
                  <EditOnly><Button size="sm" variant="ghost" onClick={() => l.setPrepaying(p.id)}>
                    Check
                  </Button></EditOnly>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}

export function PrepaymentForm({
  links: l,
  payment: p,
  options,
}: {
  links: LoanLinks;
  payment: LoanPosting;
  options: LoanPosting[];
}) {
  const [loan, setLoan] = useState(l.id);
  const [amount, setAmount] = useState(String(p.prepaid || p.suggested || p.amount));
  const [effect, setEffect] = useState<'term' | 'emi'>(p.effect || 'term');
  // Unset until edited, so the suggestion follows the amount.
  const [emi, setEmi] = useState(p.emi ? String(p.emi) : undefined);
  const [from, setFrom] = useState(p.emiFrom || undefined);
  const [quote, setQuote] = useState<LoanQuote | null>();
  const load = l.quote;
  useEffect(() => {
    let live = true;
    load(loan, p.date)
      .then((q) => live && setQuote(q))
      .catch(() => live && setQuote(null));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- load is a new function each render
  }, [loan, p.date]);

  const prepaid = Number(amount);
  const others = p.parts?.reduce((sum, x) => sum + (l.termOn(x.accountId, p.date)?.amount ?? 0), 0) ?? 0;
  // A combined payment is all prepayment, or every loan's EMI plus the extra.
  const splits = !p.review || prepaid === p.amount || Math.round((others + prepaid - p.amount) * 100) === 0;
  const validAmount = isMoney(amount) && prepaid > 0 && prepaid <= p.amount && splits;
  const clears = !!quote && prepaid >= quote.balance;
  const newEmi = emi ?? (quote && validAmount && !clears ? String(lowerEmi(quote, prepaid)) : '');
  const newFrom = from ?? quote?.nextDue ?? '';
  const canLower = isMoney(newEmi) && Number(newEmi) > 0 && isDay(newFrom) && newFrom > p.date;
  const valid = validAmount && (effect === 'term' || canLower);
  const saved = quote && validAmount && !clears ? monthsSaved(quote, prepaid) : 0;
  const save = async () => {
    if (!valid) return;
    const lowered = effect === 'emi' ? { emi: Number(newEmi), from: newFrom } : undefined;
    if (await l.savePrepayment(loan, p, prepaid, lowered)) l.setPrepaying('');
  };
  return (
    <div className={`${styles.links} ${styles.box}`}>
      <div className={styles.linkRow}>
        <label>
          Payment{' '}
          <select
            className={styles.wide}
            value={p.id}
            disabled={options.length < 2}
            onChange={(e) => l.setPrepaying(e.target.value)}
          >
            {options.map((o) => (
              <option key={o.id} value={o.id}>
                {day(o.date)} · {formatCurrency(o.amount)}
              </option>
            ))}
          </select>
        </label>
        {p.review && (
          <label>
            Loan{' '}
            <select
              value={loan}
              onChange={(e) => {
                setQuote(undefined);
                setLoan(e.target.value);
              }}
            >
              {p.parts?.map((x) => (
                <option key={x.accountId} value={x.accountId}>
                  {l.name(x.accountId)}
                </option>
              ))}
            </select>
          </label>
        )}
        <label>
          Prepaid ₹ <input inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />
        </label>
      </div>
      {!validAmount ? (
        <small>
          {splits
            ? `Enter an amount up to ${formatCurrency(p.amount)}.`
            : `Enter all ${formatCurrency(p.amount)}${p.amount > others ? `, or ${formatCurrency(p.amount - others)} if it includes this month's EMIs` : ''}. For anything else, split the payment under Combined EMI first.`}
        </small>
      ) : (
        prepaid < p.amount && (
          <small>
            The other {formatCurrency(p.amount - prepaid)} counts as the EMI.{' '}
            <button type="button" onClick={() => setAmount(String(p.amount))}>
              Use the full payment
            </button>
          </small>
        )
      )}
      <div className={styles.choices} role="radiogroup" aria-label="What the lender changed">
        {(['term', 'emi'] as const).map((k) => (
          <label key={k}>
            <input type="radio" name="prepayment-effect" checked={effect === k} onChange={() => setEffect(k)} />{' '}
            {k === 'term' ? 'Shorter term, same EMI' : 'Lower EMI, same end date'}
          </label>
        ))}
      </div>
      {effect === 'emi' ? (
        <>
          <div className={styles.linkRow}>
            <label>
              New EMI ₹ <input inputMode="decimal" value={newEmi} onChange={(e) => setEmi(e.target.value)} />
            </label>
            <label>
              From <input type="date" value={newFrom} onChange={(e) => setFrom(e.target.value)} />
            </label>
          </div>
          <small>
            {clears
              ? 'This clears the loan, so there is no EMI left to lower.'
              : newFrom && newFrom <= p.date
                ? 'The new EMI must start after the prepayment.'
                : quote
                  ? `Was ${formatCurrency(quote.emi)}. The amount is an estimate, so use your lender's figure if you have it.`
                  : quote === null
                    ? "Couldn't suggest an EMI. Enter your lender's figure."
                    : 'Working out the new EMI…'}
          </small>
        </>
      ) : (
        saved > 0 && (
          <small>
            About {saved} fewer {saved === 1 ? 'EMI' : 'EMIs'}.
          </small>
        )
      )}
      <div className={styles.formActions}>
        <Button size="sm" variant="primary" disabled={l.busy || !valid} onClick={() => void save()}>
          Save prepayment
        </Button>
        <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => l.setPrepaying('')}>
          Cancel
        </Button>
      </div>
      {l.error && <span role="alert">{l.error}</span>}
    </div>
  );
}
