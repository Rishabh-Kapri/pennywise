import { SettingsEmpty } from '@/features/settings/components/SettingsEmpty';
import { CheckCircle, WarningCircle, Repeat } from '@phosphor-icons/react';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useState } from 'react';
import { Checkbox, Button, InputField } from '@/components/common';
import { getTodaysDate, shortDay } from '@/utils/date.utils';
import { formatCurrency } from '@/utils/format';
import { BillSource } from './BillSource';
import { CardEMIList } from '../emi/CardEMI';
import { SyncNotice } from '../mail/SyncNotice';
import { EntryForm, FoundList, LoadError, PageHead, PastList, Progress } from '../owed/OwedParts';
import type { ExpectedTransaction } from '../owed/useExpectedPayments';
import { billFilledIn, billNeedsYou, billNumber, billOpen, toPay, billWaiting, useBills, type Bill, type BillInput, type Bills,
  type CardDue, type Repeating } from './useBills';
import styles from '../owed/Owed.module.css';

type BillFormProps = {
  from?: Bill;
  busy: boolean;
  cancelLabel?: string;
  onSave: (b: BillInput) => Promise<boolean>;
  onCancel: () => void;
  onSaved: () => void;
};

function BillForm({ from, busy, cancelLabel = 'Cancel', onSave, onCancel, onSaved }: BillFormProps) {
  const [party, setParty] = useState(from?.party ?? '');
  const [amount, setAmount] = useState(from?.amount ? String(from.amount) : '');
  const [dueDate, setDueDate] = useState(from?.dueDate ?? '');
  const valid = Boolean(party.trim() && /^\d+(\.\d{1,2})?$/.test(amount) && Number(amount) > 0 && dueDate);
  return (
    <EntryForm
      busy={busy}
      valid={valid}
      onSave={() => onSave({ party: party.trim(), amount: Number(amount), dueDate })}
      onCancel={onCancel}
      onSaved={onSaved}
      cancelLabel={cancelLabel}
    >
      <InputField label="Who to pay" maxLength={100} value={party} onChange={(e) => setParty(e.target.value)} />
      <InputField label="Amount ₹" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />
      <InputField label="Due" type="date" value={dueDate} onChange={(e) => setDueDate(e.target.value)} />
    </EntryForm>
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
  const canEdit = useCanEdit();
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
      {canEdit && open && mode !== 'find' && bill.suggestion && (
        <>
          <span className={styles.muted}>Could this be it? The amount or name is a little different.</span>
          <Payment bill={bill} payment={bill.suggestion} h={h} />
        </>
      )}
      {canEdit && mode === 'edit' && (
        <BillForm from={bill} busy={h.busy} onSave={(input) => h.update(bill, input)} onSaved={() => setMode(undefined)} onCancel={() => setMode(undefined)} />
      )}
      {canEdit && mode === 'find' && (
        <FoundList
          found={found}
          none="No payments around that date."
          render={(p) => <Payment key={p.id} bill={bill} payment={p} h={h} onDone={() => setMode(undefined)} />}
          onClose={() => setMode(undefined)}
        />
      )}
      {!mode && (canEdit || !!bill.files?.length) && (
        <div className={styles.actions}>
          {bill.files?.map((f, n) => (
            <Button key={f.id} size="sm" variant="ghost" title={f.fileName} onClick={() => void h.openFile(bill, f.id)}>
              {n ? `Open ${f.fileName}` : 'Open the bill'}
            </Button>
          ))}
          {canEdit && open && (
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
          {canEdit && bill.payment && (
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.unpay(bill)}>
              Not this payment
            </Button>
          )}
          {canEdit && !open && !bill.payment && (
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
  const canEdit = useCanEdit();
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
      {!canEdit ? null : editing ? (
        <BillForm
          from={bill}
          busy={h.busy}
          cancelLabel={complete ? 'Cancel' : 'Dismiss'}
          onSave={(input) => h.update(bill, input)}
          onSaved={() => setEditing(false)}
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
  const canEdit = useCanEdit();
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
      <Progress done={due.paid} total={due.total} />
      {due.newSpending > 0 && (
        <span className={styles.muted}>{formatCurrency(due.newSpending)} spent since goes on the next statement.</span>
      )}
      {canEdit && (!settled || due.confirmed) && (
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
  const canEdit = useCanEdit();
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
      {canEdit && (
        <>
          <label className={styles.check}>
            <Checkbox checked={autopay} onChange={(e) => setAutopay(e.target.checked)} /> Taken automatically
          </label>
          <label className={styles.check}>
            <Checkbox checked={subscription} onChange={(e) => setSubscription(e.target.checked)} /> Subscription
          </label>
          <div className={styles.actions}>
            <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.track(r, autopay, subscription)}>
              Track it
            </Button>
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.dismiss(r)}>
              Don't ask again
            </Button>
          </div>
        </>
      )}
    </section>
  );
}

/** Settings → Upcoming bills. */
export default function UpcomingBills() {
  const canEdit = useCanEdit();
  const h = useBills();
  const [adding, setAdding] = useState(false);
  const unclear = h.bills?.filter(billNeedsYou) ?? [];
  const open = h.bills?.filter((b) => billOpen(b) && !b.problem) ?? [];
  const done = h.bills?.filter((b) => !billOpen(b)).reverse() ?? [];
  return (
    <div className={styles.page}>
      <PageHead
        total={formatCurrency(toPay(open, h.cards))}
        note="Expected in the next 5 weeks. Spending is counted when the payment arrives."
        addLabel="Add a bill"
        onAdd={!canEdit || adding ? undefined : () => setAdding(true)}
      />
      <SyncNotice />
      {canEdit && adding && (
        <section className={`${styles.section} ${styles.card}`} aria-label="Add a bill">
          <BillForm busy={h.busy} onSave={h.add} onSaved={() => setAdding(false)} onCancel={() => setAdding(false)} />
        </section>
      )}
      <LoadError error={h.error} retry={h.retry} />
      {!h.error && h.bills && open.length + unclear.length === 0 && h.cards.length === 0 && !adding && (
        <SettingsEmpty icon={CheckCircle} success title="Nothing due">
          Bills from your email and payments you track show up here.
        </SettingsEmpty>
      )}
      {unclear.length > 0 && <h3 className={styles.heading}><WarningCircle size={20} />{unclear.length === 1 ? 'One bill needs you' : `${unclear.length} bills need you`}</h3>}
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
      {h.repeating.length > 0 && <h3 className={styles.heading}><Repeat size={20} />These look like they repeat.{canEdit && " Track them?"}</h3>}
      {h.repeating.map((r) => (
        <RepeatingCard key={r.payeeId} r={r} h={h} />
      ))}
      <PastList items={done} word="settled" render={(b) => <BillCard key={b.id} bill={b} h={h} />} />
    </div>
  );
}
