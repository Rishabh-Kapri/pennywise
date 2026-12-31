import { useState } from 'react';
import { View } from 'react-native';
import { Check } from 'lucide-react-native';
import { layout } from '../../components/layout';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { DateField } from '../../components/DateField';
import { ChoiceChips, PillButton, TextField } from '../../components/Form';
import { formatExactCurrency } from '../../utils/date';
import { KINDS, type ExpectedInput, type ExpectedKind } from './useExpectedPayments';

const money = /^\d+(\.\d{1,2})?$/;

/** Who, how much and by when. A refund is only offered for a purchase, up to what it cost. */
export function ExpectedForm({
  from,
  transactionId,
  max,
  refundLimit,
  busy,
  onSave,
  onCancel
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
  const limit = kind === 'refund' ? (refundLimit ?? max) : kind === 'lent' ? undefined : max;
  const over = limit !== undefined && Number(amount) > limit;
  const hint = kind === 'refund' && refundLimit !== undefined ? `Refund limit: ${formatExactCurrency(refundLimit)}` : '';
  const valid = Boolean(party.trim()) && money.test(amount) && Number(amount) > 0 && !over;
  const save = async () => {
    if (await onSave({ kind, party: party.trim(), amount: Number(amount), dueDate: due || null, note, transactionId })) onCancel();
  };
  return (
    <View style={layout.gapMd}>
      {from?.kind ? null : <ChoiceChips options={kinds} value={kind} onChange={setKind} />}
      <TextField label="Who owes it" maxLength={100} value={party} onChangeText={setParty} />
      <TextField label="Amount ₹" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />
      {over || hint ? (
        <AppText variant="caption" tone={over ? 'danger' : 'muted'}>
          {hint || `Up to ${formatExactCurrency(limit ?? 0)}, what you paid`}
        </AppText>
      ) : null}
      <DateField label="Due by" value={due} placeholder="No due date" onChange={setDue} />
      {due ? <PillButton label="Clear due date" onPress={() => setDue('')} /> : null}
      <TextField label="Note" maxLength={300} value={note} onChangeText={setNote} />
      <Button icon={Check} busy={busy} disabled={!valid} onPress={() => void save()}>
        Save
      </Button>
      <Button variant="ghost" onPress={onCancel}>
        Cancel
      </Button>
    </View>
  );
}
