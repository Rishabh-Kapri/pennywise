import { useState } from 'react';
import { Button, Field, Input } from '@/components/common';
import { getTodaysDate } from '@/utils/date.utils';
import { formatCurrency } from '@/utils/format';
import { BillSource } from './BillSource';
import { CardEMIList } from '../emi/CardEMI';
import { SyncNotice } from '../mail/SyncNotice';
import { shortDay } from '../owed/shortDay';
import type { ExpectedTransaction } from '../owed/useExpectedPayments';
import { billFilledIn, billNeedsYou, billNumber, billOpen, toPay, billWaiting, useBills, type Bill, type BillInput, type Bills,
  type CardDue, type Repeating } from './useBills';
import styles from '../owed/Owed.module.css';

type BillFormProps = {
  from?: Bill;
  busy: boolean;
  cancelLabel?: string;
  onSave: (b: BillInput) => Promise<boolean>;
  /** Pressed Cancel. */
  onCancel: () => void;
  onSaved?: () => void;
};

function BillForm({ from, busy, cancelLabel = 'Cancel', onSave, onCancel, onSaved }: BillFormProps) {
  const [party, setParty] = useState(from?.party ?? '');
  const [amount, setAmount] = useState(from?.amount ? String(from.amount) : '');
  const [dueDate, setDueDate] = useState(from?.dueDate ?? '');
  const valid = party.trim() && /^\d+(\.\d{1,2})?$/.test(amount) && Number(amount) > 0 && dueDate;
  return (
    <form
      className={styles.form}
      onSubmit={(e) => {
        e.preventDefault();
        if (valid) void onSave({ party: party.trim(), amount: Number(amount), dueDate }).then((saved) => saved && onSaved?.());
      }}
    >
      <Field label="Who to pay">
        {(id) => <Input id={id} maxLength={100} value={party} onChange={(e) => setParty(e.target.value)} />}
      </Field>
      <Field label="Amount ₹">
        {(id) => <Input id={id} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />}
      </Field>
      <Field label="Due">
        {(id) => <Input id={id} type="date" value={dueDate} onChange={(e) => setDueDate(e.target.value)} />}
      </Field>
      <div className={`${styles.actions} ${styles.wide}`}>
        <Button type="submit" size="sm" disabled={busy || !valid}>
          Save
        </Button>
        <Button size="sm" variant="ghost" disabled={busy} onClick={onCancel}>
          {cancelLabel}
        </Button>
      </div>
    </form>
  );
}

function Payment({ bill, payment, h, onDone }: { bill: Bill; payment: ExpectedTransaction; h: Bills; onDone?: () => void }) {
  return (
    <div className={`${styles.suggestion} ${styles.row}`}>
      <span>
        {formatCurrency(-payment.amount)} to {payment.payee || 'no payee'}{' '}
        <span className={styles.muted}>
          · {shortDay(payment.date)} · {payment.account}
        </span>
      </span>
      <Button
        size="sm"
        variant="secondary"
        disabled={h.busy}
        onClick={() => void h.pay(bill, payment.id).then((done) => done && onDone?.())}
      >
        This paid it
      </Button>
    </div>
  );
}

function BillCard({ bill, h }: { bill: Bill; h: Bills }) {
  const [mode, setMode] = useState<'edit' | 'find'>();
  const [found, setFound] = useState<ExpectedTransaction[]>();
  const open = billOpen(bill);
  const find = () => {
    setMode('find');
    setFound(undefined);
    h.candidates(bill.id).then(setFound, () => setFound([]));
  };
  return (
    <section className={`${styles.section} ${styles.card}`} aria-label={`${bill.party} bill`}>
      <div className={styles.row}>
        <span className={styles.name}>{bill.party}</span>
        <span className={styles.amount}>
          {open && bill.estimated && <span className={styles.muted}>about </span>}
          {formatCurrency(bill.payment ? -bill.payment.amount : bill.amount)}
        </span>
      </div>
      <div className={styles.row}>
        <span className={styles.muted}>
          {shortDay(bill.dueDate)}
          {bill.account && ` · ${bill.account}`}
          {billNumber(bill)}
          {open && bill.estimated && ' · waiting for the bill'}
        </span>
        <span className={bill.status === 'unconfirmed' ? styles.overdue : styles.muted}>
          {open && billWaiting(bill, getTodaysDate())}
          {bill.status === 'paid' && (bill.payment ? `Paid ${shortDay(bill.payment.date)}` : 'Marked paid')}
          {bill.status === 'dismissed' && 'Dismissed'}
        </span>
      </div>
      {open && mode !== 'find' && bill.suggestion && (
        <>
          <span className={styles.muted}>Could this be it? The amount or name is a little different.</span>
          <Payment bill={bill} payment={bill.suggestion} h={h} />
        </>
      )}
      {mode === 'edit' && (
        <BillForm from={bill} busy={h.busy} onSave={(input) => h.update(bill, input)} onSaved={() => setMode(undefined)} onCancel={() => setMode(undefined)} />
      )}
      {mode === 'find' && (
        <>
          {!found && <span className={styles.muted}>Looking…</span>}
          {found?.length === 0 && <span className={styles.muted}>No payments around that date.</span>}
          {found?.map((p) => <Payment key={p.id} bill={bill} payment={p} h={h} onDone={() => setMode(undefined)} />)}
          <div className={styles.actions}>
            <Button size="sm" variant="ghost" onClick={() => setMode(undefined)}>
              Close
            </Button>
          </div>
        </>
      )}
      {!mode && (
        <div className={styles.actions}>
          {bill.files?.map((f, n) => (
            <Button key={f.id} size="sm" variant="ghost" title={f.fileName} onClick={() => void h.openFile(bill, f.id)}>
              {n ? `Open ${f.fileName}` : 'Open the bill'}
            </Button>
          ))}
          {open && (
            <>
              <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.update(bill, { closed: 'paid' })}>
                Mark paid
              </Button>
              <Button size="sm" variant="ghost" onClick={find}>
                Find the payment
              </Button>
              <Button size="sm" variant="ghost" onClick={() => setMode('edit')}>
                Edit
              </Button>
              <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.update(bill, { closed: 'dismissed' })}>
                Dismiss
              </Button>
            </>
          )}
          {bill.payment && (
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.unpay(bill)}>
              Not this payment
            </Button>
          )}
          {!open && !bill.payment && (
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.update(bill, { closed: '' })}>
              Reopen
            </Button>
          )}
        </div>
      )}
    </section>
  );
}

/** A bill whose email couldn't be read in full, or that may be one already listed. */
function UnclearCard({ bill, h }: { bill: Bill; h: Bills }) {
  const complete = billFilledIn(bill);
  const [editing, setEditing] = useState(!complete);
  return (
    <section className={`${styles.section} ${styles.card}`} aria-label={`${bill.party} bill needs you`}>
      <div className={styles.row}>
        <span className={styles.name}>{bill.party}</span>
        {bill.amount > 0 && <span className={styles.amount}>{formatCurrency(bill.amount)}</span>}
      </div>
      {(bill.dueDate || bill.connection) && (
        <span className={styles.muted}>
          {bill.dueDate ? shortDay(bill.dueDate) : 'No due date'}
          {billNumber(bill)}
        </span>
      )}
      <span>{bill.problem}</span>
      {bill.fromMessage && <BillSource bill={bill} />}
      {editing ? (
        <BillForm
          from={bill}
          busy={h.busy}
          cancelLabel={complete ? 'Cancel' : 'Dismiss'}
          onSave={(input) => h.update(bill, input)}
          onCancel={() => (complete ? setEditing(false) : void h.update(bill, { closed: 'dismissed' }))}
        />
      ) : (
        <div className={styles.actions}>
          <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.update(bill, {})}>
            Keep it
          </Button>
          <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.update(bill, { closed: 'paid' })}>
            Mark paid
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setEditing(true)}>
            Edit
          </Button>
          <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.update(bill, { closed: 'dismissed' })}>
            Dismiss
          </Button>
        </div>
      )}
    </section>
  );
}

function CardDueCard({ due, h }: { due: CardDue; h: Bills }) {
  const settled = due.status === 'paid';
  return (
    <section className={`${styles.section} ${styles.card}`} aria-label={`${due.card} statement`}>
      <div className={styles.row}>
        <span className={styles.name}>{due.card} statement</span>
        <span className={styles.amount}>{formatCurrency(settled ? due.total : due.remaining)}</span>
      </div>
      <div className={styles.row}>
        <span className={styles.muted}>
          {due.paid > due.total
            ? `${formatCurrency(due.paid)} paid, more than the ${formatCurrency(due.total)} due`
            : `${formatCurrency(due.paid)} of ${formatCurrency(due.total)} paid`}
          {!settled && due.minimum ? ` · minimum ${formatCurrency(due.minimum)}` : ''}
        </span>
        <span className={due.status === 'unconfirmed' ? styles.overdue : styles.muted}>
          {settled ? (due.confirmed ? 'Marked paid' : 'Paid') : due.status === 'unconfirmed' ? 'Payment not seen yet' : `Due ${shortDay(due.dueDate)}`}
        </span>
      </div>
      <div className={styles.track}>
        <span style={{ width: `${Math.min(100, (due.paid / due.total) * 100)}%` }} />
      </div>
      {due.newSpending > 0 && (
        <span className={styles.muted}>{formatCurrency(due.newSpending)} spent since goes on the next statement.</span>
      )}
      {(!settled || due.confirmed) && (
        <div className={styles.actions}>
          <Button size="sm" variant={settled ? 'ghost' : 'secondary'} disabled={h.busy} onClick={() => void h.settleCard(due, !settled)}>
            {settled ? 'Reopen' : 'Mark paid'}
          </Button>
        </div>
      )}
    </section>
  );
}

function RepeatingCard({ r, h }: { r: Repeating; h: Bills }) {
  const [autopay, setAutopay] = useState(false);
  const [subscription, setSubscription] = useState(r.fixed);
  return (
    <section className={`${styles.section} ${styles.card}`} aria-label={`${r.payee} repeats`}>
      <div className={styles.row}>
        <span className={styles.name}>{r.payee}</span>
        <span className={styles.amount}>
          {!r.fixed && <span className={styles.muted}>about </span>}
          {formatCurrency(-r.amount)}
        </span>
      </div>
      <span className={styles.muted}>
        Paid every month from {r.account}, last on {shortDay(r.lastDate)}.
      </span>
      <label className={styles.check}>
        <input type="checkbox" checked={autopay} onChange={(e) => setAutopay(e.target.checked)} /> Taken automatically
      </label>
      <label className={styles.check}>
        <input type="checkbox" checked={subscription} onChange={(e) => setSubscription(e.target.checked)} /> Subscription
      </label>
      <div className={styles.actions}>
        <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.track(r, autopay, subscription)}>
          Track it
        </Button>
        <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.dismiss(r)}>
          Don't ask again
        </Button>
      </div>
    </section>
  );
}

/** Settings → Upcoming bills. */
export default function UpcomingBills() {
  const h = useBills();
  const [adding, setAdding] = useState(false);
  const [past, setPast] = useState(false);
  const unclear = h.bills?.filter(billNeedsYou) ?? [];
  const open = h.bills?.filter((b) => billOpen(b) && !b.problem) ?? [];
  const done = h.bills?.filter((b) => !billOpen(b)).reverse() ?? [];
  return (
    <div className={styles.page}>
      <div className={styles.row}>
        <div>
          <div className={styles.total}>{formatCurrency(toPay(open, h.cards))}</div>
          <div className={styles.muted}>Expected in the next 5 weeks. Spending is counted when the payment arrives.</div>
        </div>
        {!adding && (
          <Button size="sm" onClick={() => setAdding(true)}>
            Add a bill
          </Button>
        )}
      </div>
      <SyncNotice />
      {adding && (
        <section className={`${styles.section} ${styles.card}`} aria-label="Add a bill">
          <BillForm busy={h.busy} onSave={h.add} onSaved={() => setAdding(false)} onCancel={() => setAdding(false)} />
        </section>
      )}
      {h.error && (
        <div role="alert" className={styles.row}>
          {h.error}
          <Button size="sm" variant="ghost" onClick={h.retry}>
            Retry
          </Button>
        </div>
      )}
      {h.bills && open.length + unclear.length === 0 && h.cards.length === 0 && !adding && (
        <p className={styles.muted}>Nothing due. Bills from your email and payments you track show up here.</p>
      )}
      {unclear.length > 0 && <p>{unclear.length === 1 ? 'One bill needs you' : `${unclear.length} bills need you`}</p>}
      {unclear.map((b) => (
        <UnclearCard key={`${b.id}:${b.amount}:${b.dueDate}`} bill={b} h={h} />
      ))}
      {h.cards.map((d) => (
        <CardDueCard key={d.accountId} due={d} h={h} />
      ))}
      {open.map((b) => (
        <BillCard key={b.id} bill={b} h={h} />
      ))}
      <CardEMIList />
      {h.repeating.length > 0 && <p>These look like they repeat. Track them?</p>}
      {h.repeating.map((r) => (
        <RepeatingCard key={r.payeeId} r={r} h={h} />
      ))}
      {done.length > 0 && (
        <Button size="sm" variant="ghost" aria-expanded={past} onClick={() => setPast(!past)}>
          {past ? 'Hide settled' : `Show ${done.length} settled`}
        </Button>
      )}
      {past && done.map((b) => <BillCard key={b.id} bill={b} h={h} />)}
    </div>
  );
}
