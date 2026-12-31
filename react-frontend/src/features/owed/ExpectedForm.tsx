import { useState } from 'react';
import { Field, Input, Options, Select } from '@/components/common';
import { formatBudgetAmount } from '@/utils/format';
import { EntryForm } from './OwedParts';
import { KINDS, type ExpectedInput, type ExpectedKind } from './useExpectedPayments';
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
