import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { Button, Field, Input, Options, Select } from '@/components/common';
import { getTodaysDate, shortDay } from '@/utils/date.utils';
import { formatBudgetAmount, formatCurrency } from '@/utils/format';
import { describeParts } from '../transactions/split';
import { EntryForm, FoundList, Progress } from './OwedParts';
import {
  isOpen,
  KINDS,
  nextWeek,
  offersCategory,
  overdueBy,
  remaining,
  type ExpectedInput,
  type ExpectedKind,
  type ExpectedPayment,
  type ExpectedPayments,
  type ExpectedTransaction,
} from './useExpectedPayments';
import styles from './Owed.module.css';

const money = /^\d+(\.\d{1,2})?$/;

/** Who, how much and by when. A refund is only offered for a purchase, up to what it cost. */
export function ExpectedForm({
  from,
  transactionId,
  max,
  refundLimit,
  busy,
  onSave,
  onCancel,
}: {
  from?: Partial<ExpectedInput>;
  transactionId?: string;
  max?: number;
  refundLimit?: number;
  busy: boolean;
  onSave: (input: ExpectedInput) => Promise<boolean>;
  onCancel: () => void;
}) {
  const kinds = KINDS.filter((k) => k.value !== 'refund' || transactionId);
  const [kind, setKind] = useState<ExpectedKind>(from?.kind ?? kinds[0].value);
  const [party, setParty] = useState(from?.party ?? '');
  const [amount, setAmount] = useState(from?.amount ? String(from.amount) : '');
  const [due, setDue] = useState(from?.dueDate ?? '');
  const [note, setNote] = useState(from?.note ?? '');
  const limit = kind === 'refund' ? refundLimit ?? max : kind === 'lent' ? undefined : max;
  const over = limit !== undefined && Number(amount) > limit;
  const hint = kind === 'refund' && refundLimit !== undefined && `Refund limit: ${formatBudgetAmount(refundLimit)}`;
  const valid = Boolean(party.trim()) && money.test(amount) && Number(amount) > 0 && !over;
  const editing = Boolean(from?.kind);
  return (
    <EntryForm
      busy={busy}
      valid={valid}
      onSave={() =>
        onSave({ kind, party: party.trim(), amount: Number(amount), dueDate: due || null, note, transactionId })
      }
      onCancel={onCancel}
    >
      {!editing && (
        <Field label="What for">
          {(id) => (
            <Select id={id} value={kind} onChange={(e) => setKind(e.target.value as ExpectedKind)}>
              <Options items={kinds} />
            </Select>
          )}
        </Field>
      )}
      <Field label="Who owes it">
        {(id) => <Input id={id} maxLength={100} value={party} onChange={(e) => setParty(e.target.value)} />}
      </Field>
      <Field label="Amount ₹" hint={hint} error={over && (hint || `Up to ${formatBudgetAmount(limit)}, what you paid`)}>
        {(id) => <Input id={id} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />}
      </Field>
      <Field label="Due by (optional)">
        {(id) => <Input id={id} type="date" value={due} onChange={(e) => setDue(e.target.value)} />}
      </Field>
      <Field label="Note (optional)" className={styles.wide}>
        {(id) => <Input id={id} maxLength={300} value={note} onChange={(e) => setNote(e.target.value)} />}
      </Field>
    </EntryForm>
  );
}

function Credit({ e, credit, h, suggested, onDone }: { e: ExpectedPayment; credit: ExpectedTransaction; h: ExpectedPayments; suggested?: boolean; onDone?: () => void }) {
  const offer = offersCategory(e, credit);
  const [useCategory, setUseCategory] = useState(e.kind === 'refund');
  const [part, setPart] = useState('');
  const categories = useAppSelector((state) => state.categories.allCategories);
  const nameOf = (id: string) => categories.find((c) => c.id === id)?.name;
  const parts = e.transaction?.categoryParts ?? [];
  const match = () => (offer === 'ask' ? h.match(e, credit.id, Boolean(part), part) : h.match(e, credit.id, Boolean(offer) && useCategory));
  return (
    <div className={styles.suggestion}>
      <div className={styles.row}>
        <span>
          {credit.payee || 'No payee'}{' '}
          <span className={styles.muted}>
            · {shortDay(credit.date)} · {credit.account}
          </span>
        </span>
        <span className={styles.amount}>+{formatCurrency(credit.amount)}</span>
      </div>
      {offer === 'ask' && (
        <Field label="Put it back in">
          {(id) => (
            <Select id={id} value={part} onChange={(x) => setPart(x.target.value)}>
              <option value="">Keep its own category</option>
              {parts.map((p) => (
                <option key={p.categoryId} value={p.categoryId}>
                  {nameOf(p.categoryId) ?? 'Category'}
                </option>
              ))}
            </Select>
          )}
        </Field>
      )}
      {offer && offer !== 'ask' && (
        <label className={styles.check}>
          <input type="checkbox" checked={useCategory} onChange={(x) => setUseCategory(x.target.checked)} />
          {offer === 'split'
            ? `Split it like the purchase: ${describeParts(parts, nameOf)}`
            : `Put it back in ${nameOf(offer.categoryId) ?? e.transaction?.categoryName}`}
        </label>
      )}
      <div className={styles.actions}>
        <Button
          size="sm"
          variant="secondary"
          disabled={h.busy}
          onClick={() => void match().then((done) => done && onDone?.())}
        >
          This is it
        </Button>
        {suggested && (
          <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.refuse(e, credit.id)}>
            Not this one
          </Button>
        )}
      </div>
    </div>
  );
}

/** One expected payment: what's left, what came in, and how to match the rest. */
export function ExpectedCard({ e, h, inTransaction }: { e: ExpectedPayment; h: ExpectedPayments; inTransaction?: boolean }) {
  const canEdit = useCanEdit();
  const [mode, setMode] = useState<'edit' | 'find' | 'remove'>();
  const [found, setFound] = useState<ExpectedTransaction[]>();
  const open = isOpen(e);
  const late = e.status === 'overdue' && e.dueDate ? overdueBy(e.dueDate, getTodaysDate()) : 0;
  const find = () => {
    setMode('find');
    setFound(undefined);
    h.candidates(e.id).then(setFound, () => setFound([]));
  };
  return (
    <section className={`${styles.section} ${styles.card}`} aria-label={`${e.party} ${formatCurrency(e.amount)}`}>
      <div className={styles.row}>
        <span className={styles.name}>{e.party}</span>
        <span className={styles.amount}>{formatCurrency(open ? remaining(e) : e.received)}</span>
      </div>
      <div className={styles.row}>
        <span className={styles.muted}>
          {KINDS.find((k) => k.value === e.kind)?.label}
          {e.transaction && !inTransaction && ` for ${e.transaction.payee || 'a payment'} on ${shortDay(e.transaction.date)}`}
          {e.note && ` · ${e.note}`}
        </span>
        {late > 0 ? (
          <span className={styles.overdue}>
            {late} {late === 1 ? 'day' : 'days'} overdue
          </span>
        ) : (
          <span className={styles.muted}>
            {e.status === 'received' && 'Received'}
            {e.status === 'closed' && 'No longer expected'}
            {open && (e.dueDate ? `Due ${shortDay(e.dueDate)}` : 'No due date')}
          </span>
        )}
      </div>
      {e.received > 0 && open && (
        <>
          <Progress done={e.received} total={e.amount} />
          <span className={styles.muted}>
            {formatCurrency(e.received)} of {formatCurrency(e.amount)} received
          </span>
        </>
      )}
      {e.matches.map((m) => (
        <div key={m.id} className={styles.row}>
          <span className={styles.muted}>
            {formatCurrency(m.amount)} on {shortDay(m.date)}, {m.payee || m.account}
          </span>
          {canEdit && (
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.unmatch(e, m.id)}>
              Unlink
            </Button>
          )}
        </div>
      ))}
      {e.follow && <span className={styles.muted}>{e.follow.text}</span>}
      {canEdit && open && e.suggestion && mode !== 'find' && (
        <Credit key={e.suggestion.id} e={e} credit={e.suggestion} h={h} suggested />
      )}
      {canEdit && mode === 'edit' && (
        <ExpectedForm
          from={{ ...e, dueDate: e.dueDate ?? null }}
          transactionId={e.transaction?.id}
          max={e.transaction ? -e.transaction.amount : undefined}
          refundLimit={e.refundLimit}
          busy={h.busy}
          onSave={(input) => h.update(e, input)}
          onCancel={() => setMode(undefined)}
        />
      )}
      {canEdit && mode === 'find' && (
        <FoundList
          found={found}
          none="No money has come in that could be this."
          render={(c) => <Credit key={c.id} e={e} credit={c} h={h} onDone={() => setMode(undefined)} />}
          onClose={() => setMode(undefined)}
        />
      )}
      {canEdit && mode === 'remove' && (
        <div className={styles.row}>
          <span>Remove this? Transactions stay as they are.</span>
          <div className={styles.actions}>
            <Button size="sm" variant="danger" disabled={h.busy} onClick={() => void h.remove(e)}>
              Remove
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setMode(undefined)}>
              Keep
            </Button>
          </div>
        </div>
      )}
      {canEdit && !mode && (
        <div className={styles.actions}>
          {open && (
            <Button size="sm" variant="secondary" onClick={find}>
              Find the payment
            </Button>
          )}
          {e.follow?.state === 'check' && (
            <Button
              size="sm"
              variant="ghost"
              disabled={h.busy}
              onClick={() => void h.update(e, { dueDate: nextWeek(getTodaysDate()) })}
            >
              Wait another week
            </Button>
          )}
          <Button size="sm" variant="ghost" onClick={() => setMode('edit')}>
            Edit
          </Button>
          {e.status !== 'received' && (
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.update(e, { closed: open })}>
              {open ? 'Stop expecting' : 'Expect again'}
            </Button>
          )}
          <Button size="sm" variant="ghost" onClick={() => setMode('remove')}>
            Remove
          </Button>
        </div>
      )}
    </section>
  );
}
