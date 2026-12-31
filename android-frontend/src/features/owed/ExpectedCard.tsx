import { useCanEdit } from '../sharing/useCanEdit';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { useAppSelector } from '../../app/hooks';
import { layout } from '../../components/layout';
import { AppText, Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { ChoiceChips, PillButton, SwitchRow, TextField } from '../../components/Form';
import { colors, radii, spacing } from '../../theme';
import { confirmDestructive } from '../../utils/confirm';
import { formatCurrency, formatDayMonthYear, formatExactCurrency, todayKey } from '../../utils/date';
import { DateField } from '../../components/DateField';
import { describeParts } from '../transactions/split';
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
  type ExpectedTransaction
} from './useExpectedPayments';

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
      <Button disabled={busy || !valid} onPress={() => void save()}>
        Save
      </Button>
      <Button variant="ghost" onPress={onCancel}>
        Cancel
      </Button>
    </View>
  );
}

function Credit({
  e,
  credit,
  h,
  suggested,
  onDone
}: {
  e: ExpectedPayment;
  credit: ExpectedTransaction;
  h: ExpectedPayments;
  suggested?: boolean;
  onDone?: () => void;
}) {
  const offer = offersCategory(e, credit);
  const [useCategory, setUseCategory] = useState(e.kind === 'refund');
  const [part, setPart] = useState('');
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const nameOf = (id: string) => groups.flatMap((g) => g.categories).find((c) => c.id === id)?.name;
  const parts = e.transaction?.categoryParts ?? [];
  const match = async () => {
    const categorize = offer === 'ask' ? Boolean(part) : Boolean(offer) && useCategory;
    if (await h.match(e, credit.id, categorize, part)) onDone?.();
  };
  return (
    <View style={styles.credit}>
      <View style={layout.rowSm}>
        <View style={layout.grow}>
          <AppText numberOfLines={1}>{credit.payee || 'No payee'}</AppText>
          <Caption numberOfLines={1}>
            {formatDayMonthYear(credit.date)} · {credit.account}
          </Caption>
        </View>
        <AppText tabular>+{formatCurrency(credit.amount)}</AppText>
      </View>
      {offer === 'ask' ? (
        <>
          <Caption>Put it back in</Caption>
          <ChoiceChips
            options={[
              { value: '', label: 'Keep its own category' },
              ...parts.map((p) => ({ value: p.categoryId, label: nameOf(p.categoryId) ?? 'Category' }))
            ]}
            value={part}
            onChange={setPart}
          />
        </>
      ) : offer ? (
        <SwitchRow
          title={
            offer === 'split'
              ? `Split it like the purchase: ${describeParts(parts, nameOf)}`
              : `Put it back in ${nameOf(offer.categoryId) ?? e.transaction?.categoryName}`
          }
          value={useCategory}
          onChange={setUseCategory}
        />
      ) : null}
      <Button size="sm" variant="secondary" disabled={h.busy} onPress={() => void match()}>
        This is it
      </Button>
      {suggested ? (
        <Button size="sm" variant="ghost" disabled={h.busy} onPress={() => void h.refuse(e, credit.id)}>
          Not this one
        </Button>
      ) : null}
    </View>
  );
}

/** One expected payment: what's left, what came in, and how to match the rest. */
export function ExpectedCard({ e, h, inTransaction }: { e: ExpectedPayment; h: ExpectedPayments; inTransaction?: boolean }) {
  const canEdit = useCanEdit();
  const [mode, setMode] = useState<'edit' | 'find'>();
  const [found, setFound] = useState<ExpectedTransaction[]>();
  const open = isOpen(e);
  const late = e.status === 'overdue' && e.dueDate ? overdueBy(e.dueDate, todayKey()) : 0;
  const due = e.dueDate ? `Due ${formatDayMonthYear(e.dueDate)}` : 'No due date';
  const waiting = late > 0 ? `${late} ${late === 1 ? 'day' : 'days'} overdue` : due;
  const when = { received: 'Received', closed: 'No longer expected', waiting, overdue: waiting }[e.status];
  const find = () => {
    setMode('find');
    setFound(undefined);
    h.candidates(e.id).then(setFound, () => setFound([]));
  };
  const remove = () =>
    confirmDestructive('Remove this?', 'Transactions stay as they are.', 'Remove', () => void h.remove(e), 'Keep');
  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <AppText weight="medium" style={layout.grow}>
          {e.party}
        </AppText>
        <AppText tabular>{formatCurrency(open ? remaining(e) : e.received)}</AppText>
      </View>
      <Caption>
        {KINDS.find((k) => k.value === e.kind)?.label}
        {e.transaction && !inTransaction
          ? ` for ${e.transaction.payee || 'a payment'} on ${formatDayMonthYear(e.transaction.date)}`
          : ''}
        {e.note ? ` · ${e.note}` : ''}
      </Caption>
      <AppText variant="caption" muted={late === 0} tone={late > 0 ? 'danger' : undefined}>
        {when}
      </AppText>
      {e.received > 0 && open ? (
        <>
          <View style={styles.track}>
            <View style={[styles.fill, { width: `${Math.min(100, (e.received / e.amount) * 100)}%` }]} />
          </View>
          <Caption>
            {formatCurrency(e.received)} of {formatCurrency(e.amount)} received
          </Caption>
        </>
      ) : null}
      {e.matches.map((m) => (
        <View key={m.id} style={layout.rowSm}>
          <Caption style={layout.grow}>
            {formatCurrency(m.amount)} on {formatDayMonthYear(m.date)}, {m.payee || m.account}
          </Caption>
          {canEdit && <PillButton label="Unlink" disabled={h.busy} onPress={() => void h.unmatch(e, m.id)} />}
        </View>
      ))}
      {e.follow ? <Caption>{e.follow.text}</Caption> : null}
      {canEdit && open && e.suggestion && mode !== 'find' ? (
        <Credit key={e.suggestion.id} e={e} credit={e.suggestion} h={h} suggested />
      ) : null}
      {canEdit && mode === 'edit' ? (
        <ExpectedForm
          from={{ ...e, dueDate: e.dueDate ?? null }}
          transactionId={e.transaction?.id}
          max={e.transaction ? -e.transaction.amount : undefined}
          refundLimit={e.refundLimit}
          busy={h.busy}
          onSave={(input) => h.update(e, input)}
          onCancel={() => setMode(undefined)}
        />
      ) : null}
      {canEdit && mode === 'find' ? (
        <>
          {found?.length ? (
            found.map((c) => <Credit key={c.id} e={e} credit={c} h={h} onDone={() => setMode(undefined)} />)
          ) : (
            <Caption>{found ? 'No money has come in that could be this.' : 'Looking…'}</Caption>
          )}
          <Button variant="ghost" size="sm" onPress={() => setMode(undefined)}>
            Close
          </Button>
        </>
      ) : null}
      {!canEdit || mode ? null : (
        <View style={layout.wrap}>
          {open ? <PillButton label="Find the payment" tone="primary" onPress={find} /> : null}
          {e.follow?.state === 'check' ? (
            <PillButton
              label="Wait another week"
              disabled={h.busy}
              onPress={() => void h.update(e, { dueDate: nextWeek(todayKey()) })}
            />
          ) : null}
          <PillButton label="Edit" onPress={() => setMode('edit')} />
          {e.status === 'received' ? null : (
            <PillButton
              label={open ? 'Stop expecting' : 'Expect again'}
              disabled={h.busy}
              onPress={() => void h.update(e, { closed: open })}
            />
          )}
          <PillButton label="Remove" tone="danger" onPress={remove} />
        </View>
      )}
    </Card>
  );
}

const styles = StyleSheet.create({
  credit: { gap: spacing.sm, padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.surfaceStrong },
  track: { height: 4, borderRadius: radii.full, backgroundColor: colors.surfaceStrong, overflow: 'hidden' },
  fill: { height: '100%', backgroundColor: colors.primary }
});
