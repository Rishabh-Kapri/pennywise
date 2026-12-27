import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { Button, Field, Input } from '@/components/common';
import { refreshTransactionList } from '@/features/transactions/store/transactionSlice';
import { formatCurrency } from '@/utils/format';
import { shortDay } from '../owed/shortDay';
import styles from '../owed/Owed.module.css';
import {
  emiRemaining,
  emiSpending,
  readEMI,
  useEMIPlans,
  type EMIPlan,
  type EMIPlanInput,
  type EMIPlans,
} from './useEMIPlans';

function EMIForm({ from, busy, onSave, onCancel }: { from?: EMIPlan; busy: boolean; onSave: (input: EMIPlanInput) => Promise<boolean>; onCancel: () => void }) {
  const [months, setMonths] = useState(from ? String(from.months) : '');
  const [instalment, setInstalment] = useState(from ? String(from.instalment) : '');
  const [firstDate, setFirstDate] = useState(from?.firstDate ?? '');
  const input = readEMI(months, instalment, firstDate);
  return (
    <form
      className={styles.form}
      onSubmit={(e) => {
        e.preventDefault();
        if (input) void onSave(input).then((saved) => saved && onCancel());
      }}
    >
      <Field label="Months">
        {(id) => <Input id={id} inputMode="numeric" value={months} onChange={(e) => setMonths(e.target.value)} />}
      </Field>
      <Field label="Monthly instalment ₹">
        {(id) => <Input id={id} inputMode="decimal" value={instalment} onChange={(e) => setInstalment(e.target.value)} />}
      </Field>
      <Field label="First instalment">
        {(id) => <Input id={id} type="date" value={firstDate} onChange={(e) => setFirstDate(e.target.value)} />}
      </Field>
      <div className={`${styles.actions} ${styles.wide}`}>
        <Button type="submit" size="sm" disabled={busy || !input}>
          Save
        </Button>
        <Button size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

function EMICard({ plan, h }: { plan: EMIPlan; h: EMIPlans }) {
  const canEdit = useCanEdit();
  const [editing, setEditing] = useState(false);
  const [open, setOpen] = useState(false);
  const [useCategory, setUseCategory] = useState(true);
  return (
    <section className={`${styles.section} ${styles.card}`} aria-label={`${plan.purchase.payee || 'Card'} EMI`}>
      <div className={styles.row}>
        <span className={styles.name}>{plan.purchase.payee || 'Card purchase'}</span>
        <span className={styles.amount}>{formatCurrency(plan.remaining)} left</span>
      </div>
      <span className={styles.muted}>
        {plan.months} × {formatCurrency(plan.instalment)} from {shortDay(plan.firstDate)} · {plan.purchase.account}
      </span>
      <div className={styles.track}>
        <span style={{ width: `${Math.min(100, (plan.paid / plan.total) * 100)}%` }} />
      </div>
      <span className={plan.status === 'credit_missing' ? styles.overdue : styles.muted}>{emiSpending(plan)}</span>
      {canEdit && plan.creditCandidates.length > 0 && (
        <>
          <span className={styles.muted}>Is this the bank’s EMI credit? It could also be a refund.</span>
          <label className={styles.check}>
            <input type="checkbox" checked={useCategory} onChange={(e) => setUseCategory(e.target.checked)} />
            {plan.purchase.categoryParts
              ? 'Split it like the purchase, so the two cancel out'
              : 'Use the purchase’s category, so the two cancel out'}
          </label>
          {plan.creditCandidates.map((c) => (
            <div key={c.id} className={`${styles.suggestion} ${styles.row}`}>
              <span>
                {formatCurrency(c.amount)} <span className={styles.muted}>· {shortDay(c.date)}</span>
              </span>
              <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.confirmCredit(plan, c.id, useCategory)}>
                This is the credit
              </Button>
            </div>
          ))}
        </>
      )}
      {open && (
        <ul className={styles.list}>
          {plan.credit && (
            <li className={styles.row}>
              <span>
                Credit {formatCurrency(plan.credit.amount)}{' '}
                <span className={styles.muted}>· {shortDay(plan.credit.date)}</span>
              </span>
              {canEdit && (
                <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.unlinkCredit(plan)}>
                  Not the credit
                </Button>
              )}
            </li>
          )}
          {plan.instalments.map((i) => (
            <li key={i.id} className={styles.row}>
              <span>
                {formatCurrency(-i.amount)} <span className={styles.muted}>· {shortDay(i.date)}</span>
              </span>
              {canEdit && (
                <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.unlinkInstalment(plan, i.id)}>
                  Not an instalment
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {canEdit && editing ? (
        <EMIForm from={plan} busy={h.busy} onSave={(input) => h.save(plan.purchase.id, input)} onCancel={() => setEditing(false)} />
      ) : (
        <div className={styles.actions}>
          {(plan.credit || plan.instalments.length > 0) && (
            <Button size="sm" variant="ghost" aria-expanded={open} onClick={() => setOpen(!open)}>
              {open ? 'Hide entries' : 'Show entries'}
            </Button>
          )}
          {canEdit && (
            <Button size="sm" variant="ghost" onClick={() => setEditing(true)}>
              Edit
            </Button>
          )}
          {canEdit && (
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.remove(plan)}>
              Not an EMI
            </Button>
          )}
        </div>
      )}
    </section>
  );
}

function Failed({ h }: { h: EMIPlans }) {
  if (!h.error) return null;
  return (
    <span role="alert">
      {h.error}{' '}
      <Button size="sm" variant="ghost" onClick={h.retry}>
        Retry
      </Button>
    </span>
  );
}

/** In a card transaction's details: the EMI it was converted to or belongs to. */
export function CardEMI({ id, canConvert }: { id: string; canConvert: boolean }) {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const h = useEMIPlans(id, () => void dispatch(refreshTransactionList()));
  const [adding, setAdding] = useState(false);
  const none = h.plans?.length === 0;
  if (none && (!canEdit || !canConvert)) return null;
  return (
    <section className={styles.section} aria-label="Card EMI">
      <div className={styles.row}>
        <span className={styles.muted}>Card EMI</span>
        {none && !adding && (
          <Button size="sm" variant="ghost" onClick={() => setAdding(true)}>
            Converted to EMI
          </Button>
        )}
      </div>
      {none && adding && <EMIForm busy={h.busy} onSave={(input) => h.save(id, input)} onCancel={() => setAdding(false)} />}
      {h.plans?.map((p) => <EMICard key={p.id} plan={p} h={h} />)}
      <Failed h={h} />
    </section>
  );
}

/** What is still committed on card EMIs, under Upcoming bills. */
export function CardEMIList() {
  const dispatch = useAppDispatch();
  const h = useEMIPlans(undefined, () => void dispatch(refreshTransactionList()));
  const [past, setPast] = useState(false);
  const open = h.plans?.filter((p) => p.remaining > 0) ?? [];
  const done = h.plans?.filter((p) => p.remaining <= 0) ?? [];
  if (!h.plans?.length) return <Failed h={h} />;
  return (
    <>
      <div className={styles.row}>
        <span>Card EMIs</span>
        <span className={styles.muted}>{formatCurrency(emiRemaining(open))} still to pay</span>
      </div>
      {open.map((p) => (
        <EMICard key={p.id} plan={p} h={h} />
      ))}
      {done.length > 0 && (
        <Button size="sm" variant="ghost" aria-expanded={past} onClick={() => setPast(!past)}>
          {past ? 'Hide finished EMIs' : `Show ${done.length} finished`}
        </Button>
      )}
      {past && done.map((p) => <EMICard key={p.id} plan={p} h={h} />)}
      <Failed h={h} />
    </>
  );
}
