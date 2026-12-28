import { useMemo, useState } from 'react';
import { useCanEdit } from '../sharing/useCanEdit';
import { StyleSheet, View } from 'react-native';
import { Plus } from 'lucide-react-native';
import { layout } from '../../components/layout';
import { AppText, Caption } from '../../components/AppText';
import { CircleButton } from '../../components/Blocks';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { PillButton, SwitchRow, TextField } from '../../components/Form';
import { Screen } from '../../components/Screen';
import { StackHeader } from '../../components/StackHeader';
import { colors, radii, spacing } from '../../theme';
import { formatCurrency, formatDayMonthYear, todayKey } from '../../utils/date';
import { CardEMIList } from '../emi/CardEMI';
import { SyncNotice } from '../mail/SyncNotice';
import { DocumentViewer } from '../documents/components/DocumentViewer';
import { DateField } from '../../components/DateField';
import type { ExpectedTransaction } from '../owed/useExpectedPayments';
import { BillSource } from './BillSource';
import {
  billFilledIn,
  billNeedsYou,
  billNumber,
  billOpen,
  billWaiting,
  toPay,
  type Bill,
  type BillInput,
  type CardDue,
  type Repeating
} from './bills';
import { useBills, type Bills } from './useBills';

function BillForm({
  from,
  busy,
  cancelLabel = 'Cancel',
  onSave,
  onCancel,
  onSaved
}: {
  from?: Bill;
  busy: boolean;
  cancelLabel?: string;
  onSave: (bill: BillInput) => Promise<boolean>;
  /** Pressed Cancel. */
  onCancel: () => void;
  onSaved?: () => void;
}) {
  const [party, setParty] = useState(from?.party ?? '');
  const [amount, setAmount] = useState(from?.amount ? String(from.amount) : '');
  const [dueDate, setDueDate] = useState(from?.dueDate ?? '');
  const valid = Boolean(party.trim() && dueDate) && /^\d+(\.\d{1,2})?$/.test(amount) && Number(amount) > 0;
  const save = async () => {
    if (await onSave({ party: party.trim(), amount: Number(amount), dueDate })) onSaved?.();
  };
  return (
    <View style={layout.gapMd}>
      <TextField label="Who to pay" maxLength={100} value={party} onChangeText={setParty} />
      <TextField label="Amount ₹" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />
      <DateField label="Due" value={dueDate} onChange={setDueDate} />
      <Button disabled={busy || !valid} onPress={() => void save()}>
        Save
      </Button>
      <Button variant="ghost" disabled={busy} onPress={onCancel}>
        {cancelLabel}
      </Button>
    </View>
  );
}

function Payment({ bill, payment, h, onDone }: { bill: Bill; payment: ExpectedTransaction; h: Bills; onDone?: () => void }) {
  const pay = async () => {
    if (await h.pay(bill, payment.id)) onDone?.();
  };
  return (
    <View style={[layout.rowSm, styles.payment]}>
      <View style={layout.grow}>
        <AppText numberOfLines={1}>
          {formatCurrency(-payment.amount)} to {payment.payee || 'no payee'}
        </AppText>
        <Caption numberOfLines={1}>
          {formatDayMonthYear(payment.date)} · {payment.account}
        </Caption>
      </View>
      <PillButton label="This paid it" tone="primary" disabled={h.busy} onPress={() => void pay()} />
    </View>
  );
}

function BillCard({ bill, h }: { bill: Bill; h: Bills }) {
  const canEdit = useCanEdit();
  const [mode, setMode] = useState<'edit' | 'find'>();
  const [found, setFound] = useState<ExpectedTransaction[]>();
  const [viewing, setViewing] = useState<{ id: string; fileName: string }>();
  // The viewer downloads again whenever this object changes.
  const file = useMemo(
    () => viewing && { ...viewing, mimeType: 'application/pdf', contentPath: `bills/${bill.id}/files/${viewing.id}` },
    [bill.id, viewing]
  );
  const open = billOpen(bill);
  const state = open
    ? billWaiting(bill, todayKey())
    : bill.status === 'dismissed'
      ? 'Dismissed'
      : bill.payment
        ? `Paid ${formatDayMonthYear(bill.payment.date)}`
        : 'Marked paid';
  const find = () => {
    setMode('find');
    setFound(undefined);
    h.candidates(bill.id).then(setFound, () => setFound([]));
  };
  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <AppText weight="medium" style={layout.grow}>
          {bill.party}
        </AppText>
        <AppText tabular>
          {open && bill.estimated ? 'about ' : ''}
          {formatCurrency(bill.payment ? -bill.payment.amount : bill.amount)}
        </AppText>
      </View>
      <Caption>
        {formatDayMonthYear(bill.dueDate)}
        {bill.account ? ` · ${bill.account}` : ''}
        {billNumber(bill)}
        {open && bill.estimated ? ' · waiting for the bill' : ''}
      </Caption>
      <AppText
        variant="caption"
        muted={bill.status !== 'unconfirmed'}
        tone={bill.status === 'unconfirmed' ? 'danger' : undefined}
      >
        {state}
      </AppText>
      {canEdit && open && mode !== 'find' && bill.suggestion ? (
        <>
          <Caption>Could this be it? The amount or name is a little different.</Caption>
          <Payment bill={bill} payment={bill.suggestion} h={h} />
        </>
      ) : null}
      {canEdit && mode === 'edit' ? (
        <BillForm
          from={bill}
          busy={h.busy}
          onSave={(input) => h.update(bill, input)}
          onSaved={() => setMode(undefined)}
          onCancel={() => setMode(undefined)}
        />
      ) : null}
      {canEdit && mode === 'find' ? (
        <>
          {found?.length ? null : (
            <Caption>{found ? 'No payments around that date.' : 'Looking…'}</Caption>
          )}
          {found?.map((p) => <Payment key={p.id} bill={bill} payment={p} h={h} onDone={() => setMode(undefined)} />)}
          <Button variant="ghost" size="sm" onPress={() => setMode(undefined)}>
            Close
          </Button>
        </>
      ) : null}
      {mode || (!canEdit && !bill.files?.length) ? null : (
        <View style={layout.wrap}>
          {bill.files?.map((f, n) => (
            <PillButton key={f.id} label={n ? `Open ${f.fileName}` : 'Open the bill'} onPress={() => setViewing(f)} />
          ))}
          {!canEdit ? null : open ? (
            <>
              <PillButton
                label="Mark paid"
                tone="primary"
                disabled={h.busy}
                onPress={() => void h.update(bill, { closed: 'paid' })}
              />
              <PillButton label="Find the payment" onPress={find} />
              <PillButton label="Edit" onPress={() => setMode('edit')} />
              <PillButton label="Dismiss" disabled={h.busy} onPress={() => void h.update(bill, { closed: 'dismissed' })} />
            </>
          ) : bill.payment ? (
            <PillButton label="Not this payment" disabled={h.busy} onPress={() => void h.unpay(bill)} />
          ) : (
            <PillButton label="Reopen" disabled={h.busy} onPress={() => void h.update(bill, { closed: '' })} />
          )}
        </View>
      )}
      {file ? <DocumentViewer doc={file} title={file.fileName} onClose={() => setViewing(undefined)} /> : null}
    </Card>
  );
}

/** A bill whose email couldn't be read in full, or that may be one already listed. */
function UnclearCard({ bill, h }: { bill: Bill; h: Bills }) {
  const canEdit = useCanEdit();
  const complete = billFilledIn(bill);
  const [editing, setEditing] = useState(!complete);
  const dismiss = () => void h.update(bill, { closed: 'dismissed' });
  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <AppText weight="medium" style={layout.grow}>
          {bill.party}
        </AppText>
        {bill.amount > 0 ? <AppText tabular>{formatCurrency(bill.amount)}</AppText> : null}
      </View>
      {bill.dueDate || bill.connection ? (
        <AppText variant="caption" muted>
          {bill.dueDate ? formatDayMonthYear(bill.dueDate) : 'No due date'}
          {billNumber(bill)}
        </AppText>
      ) : null}
      <AppText>{bill.problem}</AppText>
      {bill.fromMessage ? <BillSource bill={bill} /> : null}
      {!canEdit ? null : editing ? (
        <BillForm
          from={bill}
          busy={h.busy}
          cancelLabel={complete ? 'Cancel' : 'Dismiss'}
          onSave={(input) => h.update(bill, input)}
          onCancel={complete ? () => setEditing(false) : dismiss}
        />
      ) : (
        <View style={layout.wrap}>
          <PillButton label="Keep it" tone="primary" disabled={h.busy} onPress={() => void h.update(bill, {})} />
          <PillButton label="Mark paid" disabled={h.busy} onPress={() => void h.update(bill, { closed: 'paid' })} />
          <PillButton label="Edit" onPress={() => setEditing(true)} />
          <PillButton label="Dismiss" disabled={h.busy} onPress={dismiss} />
        </View>
      )}
    </Card>
  );
}

function CardDueCard({ due, h }: { due: CardDue; h: Bills }) {
  const canEdit = useCanEdit();
  const settled = due.status === 'paid';
  const state = settled
    ? due.confirmed
      ? 'Marked paid'
      : 'Paid'
    : due.status === 'unconfirmed'
      ? 'Payment not seen yet'
      : `Due ${formatDayMonthYear(due.dueDate)}`;
  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <AppText weight="medium" style={layout.grow}>
          {due.card} statement
        </AppText>
        <AppText tabular>{formatCurrency(settled ? due.total : due.remaining)}</AppText>
      </View>
      <Caption>
        {due.paid > due.total
          ? `${formatCurrency(due.paid)} paid, more than the ${formatCurrency(due.total)} due`
          : `${formatCurrency(due.paid)} of ${formatCurrency(due.total)} paid`}
        {!settled && due.minimum ? ` · minimum ${formatCurrency(due.minimum)}` : ''}
      </Caption>
      <AppText variant="caption" muted={due.status !== 'unconfirmed'} tone={due.status === 'unconfirmed' ? 'danger' : undefined}>
        {state}
      </AppText>
      <View style={styles.track}>
        <View style={[styles.fill, { width: `${Math.min(100, (due.paid / due.total) * 100)}%` }]} />
      </View>
      {due.newSpending > 0 ? (
        <Caption>{formatCurrency(due.newSpending)} spent since goes on the next statement.</Caption>
      ) : null}
      {canEdit && (!settled || due.confirmed) ? (
        <View style={layout.wrap}>
          <PillButton
            label={settled ? 'Reopen' : 'Mark paid'}
            tone={settled ? 'default' : 'primary'}
            disabled={h.busy}
            onPress={() => void h.settleCard(due, !settled)}
          />
        </View>
      ) : null}
    </Card>
  );
}

function RepeatingCard({ r, h }: { r: Repeating; h: Bills }) {
  const canEdit = useCanEdit();
  const [autopay, setAutopay] = useState(false);
  const [subscription, setSubscription] = useState(r.fixed);
  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <AppText weight="medium" style={layout.grow}>
          {r.payee}
        </AppText>
        <AppText tabular>
          {r.fixed ? '' : 'about '}
          {formatCurrency(-r.amount)}
        </AppText>
      </View>
      <Caption>
        Paid every month from {r.account}, last on {formatDayMonthYear(r.lastDate)}.
      </Caption>
      {canEdit && (
        <>
          <SwitchRow title="Taken automatically" value={autopay} onChange={setAutopay} />
          <SwitchRow title="Subscription" value={subscription} onChange={setSubscription} />
          <View style={layout.wrap}>
            <PillButton label="Track it" tone="primary" disabled={h.busy} onPress={() => void h.track(r, autopay, subscription)} />
            <PillButton label="Don't ask again" disabled={h.busy} onPress={() => void h.dismiss(r)} />
          </View>
        </>
      )}
    </Card>
  );
}

/** Bills read from email and payments being tracked, until each is paid. */
export function BillsScreen() {
  const canEdit = useCanEdit();
  const h = useBills();
  const [adding, setAdding] = useState(false);
  const [past, setPast] = useState(false);
  const unclear = h.bills?.filter(billNeedsYou) ?? [];
  const open = h.bills?.filter((b) => billOpen(b) && !b.problem) ?? [];
  const done = h.bills?.filter((b) => !billOpen(b)).reverse() ?? [];
  return (
    <Screen style={{ gap: spacing.lg }}>
      <StackHeader
        title="Upcoming bills"
        right={canEdit && (
          <CircleButton label="Add a bill" size={38} onPress={() => setAdding(true)}>
            <Plus size={18} color={colors.text} />
          </CircleButton>
        )}
      />
      <Card style={{ gap: spacing.xs }}>
        <AppText variant="heading" tabular>
          {formatCurrency(toPay(open, h.cards))}
        </AppText>
        <Caption>Expected in the next 5 weeks. Spending is counted when the payment arrives.</Caption>
      </Card>
      <SyncNotice />
      {canEdit && adding ? (
        <Card>
          <BillForm busy={h.busy} onSave={h.add} onSaved={() => setAdding(false)} onCancel={() => setAdding(false)} />
        </Card>
      ) : null}
      {h.error ? (
        <Button variant="ghost" onPress={h.retry}>
          {h.error + ' Retry'}
        </Button>
      ) : null}
      {h.bills && open.length + unclear.length === 0 && h.cards.length === 0 && !adding ? (
        <AppText muted>Nothing due. Bills from your email and payments you track show up here.</AppText>
      ) : null}
      {unclear.length ? (
        <AppText>{unclear.length === 1 ? 'One bill needs you' : `${unclear.length} bills need you`}</AppText>
      ) : null}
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
      {h.repeating.length ? <AppText>These look like they repeat.{canEdit && " Track them?"}</AppText> : null}
      {h.repeating.map((r) => (
        <RepeatingCard key={r.payeeId} r={r} h={h} />
      ))}
      {done.length ? (
        <Button variant="ghost" onPress={() => setPast(!past)}>
          {past ? 'Hide settled' : `Show ${done.length} settled`}
        </Button>
      ) : null}
      {past ? done.map((b) => <BillCard key={b.id} bill={b} h={h} />) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  track: { height: 4, borderRadius: radii.full, backgroundColor: colors.surfaceStrong, overflow: 'hidden' },
  fill: { height: '100%', backgroundColor: colors.primary },
  payment: { padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.surfaceStrong }
});
