import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { CalendarPlus, Check, CircleCheck, CircleSlash, HandCoins, ReceiptIndianRupee, Undo2, type LucideIcon } from 'lucide-react-native';
import { AppText, Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { PillButton } from '../../components/Form';
import { layout } from '../../components/layout';
import { ProgressBar } from '../../components/ProgressBar';
import { SkeletonList } from '../../components/Skeleton';
import { colors, radii, spacing } from '../../theme';
import { formatCurrency, formatDayMonthYear, todayKey } from '../../utils/date';
import { readableDay } from '../../utils/day';
import { confirmDestructive } from '../../utils/confirm';
import { useCanEdit } from '../sharing/useCanEdit';
import { ExpectedForm } from './ExpectedForm';
import { answeredText, expectedText, expectedTitle, isOpen, lateText } from './owedText';
import { useCreditChoice } from './useCreditChoice';
import { nextWeek, type ExpectedKind, type ExpectedPayment, type ExpectedPayments, type ExpectedTransaction } from './useExpectedPayments';
import { WatchRow } from './WatchRow';

const ICONS: Record<ExpectedKind, LucideIcon> = { refund: Undo2, reimbursement: ReceiptIndianRupee, lent: HandCoins };

/** A credit picked by hand. */
function Found({ e, credit, h, onDone }: { e: ExpectedPayment; credit: ExpectedTransaction; h: ExpectedPayments; onDone: () => void }) {
  const { question, match } = useCreditChoice(e, credit, h);
  return (
    <View style={styles.found}>
      <View style={layout.rowSm}>
        <View style={layout.grow}>
          <AppText numberOfLines={1}>{credit.payee || 'No payee'}</AppText>
          <Caption numberOfLines={1}>{formatDayMonthYear(credit.date)} · {credit.account}</Caption>
        </View>
        <AppText tabular>+{formatCurrency(credit.amount)}</AppText>
      </View>
      {question}
      <Button size="sm" variant="secondary" icon={Check} disabled={h.busy} onPress={() => void match().then((done) => done && onDone())}>
        This is it
      </Button>
    </View>
  );
}

/** What it's for, what came in, and every way to change it. */
function Details({ e, h, inTransaction }: { e: ExpectedPayment; h: ExpectedPayments; inTransaction?: boolean }) {
  const canEdit = useCanEdit();
  const [mode, setMode] = useState<'edit' | 'find'>();
  const [found, setFound] = useState<ExpectedTransaction[]>();
  const open = isOpen(e);
  const close = () => setMode(undefined);
  const find = () => {
    setMode('find');
    setFound(undefined);
    h.candidates(e.id).then(setFound, () => setFound([]));
  };
  const remove = () =>
    confirmDestructive('Remove this?', 'Transactions stay as they are.', 'Remove', () => void h.remove(e), 'Keep');
  const about = [
    e.transaction && !inTransaction && `For ${e.transaction.payee || 'a payment'} on ${formatDayMonthYear(e.transaction.date)}`,
    // The row itself has it, unless it's asking or done.
    e.dueDate && (e.suggestion || !open) && `Due ${formatDayMonthYear(e.dueDate)}`,
    e.note
  ].filter(Boolean);
  return (
    <>
      {about.length > 0 ? <Caption>{about.join(' · ')}</Caption> : null}
      {e.received > 0 && open ? (
        <>
          <ProgressBar percent={(e.received / e.amount) * 100} height={5} />
          <Caption>{formatCurrency(e.received)} of {formatCurrency(e.amount)} received</Caption>
        </>
      ) : null}
      {e.matches.map((m) => (
        <View key={m.id} style={layout.rowSm}>
          <Caption style={layout.grow}>
            {formatCurrency(m.amount)} on {formatDayMonthYear(m.date)}, {m.payee || m.account}
          </Caption>
          {canEdit ? <PillButton label="Unlink" disabled={h.busy} onPress={() => void h.unmatch(e, m.id)} /> : null}
        </View>
      ))}
      {canEdit && mode === 'edit' ? (
        <ExpectedForm
          from={{ ...e, dueDate: e.dueDate ?? null }}
          transactionId={e.transaction?.id}
          max={e.transaction ? -e.transaction.amount : undefined}
          refundLimit={e.refundLimit}
          busy={h.busy}
          onSave={(input) => h.update(e, input)}
          onCancel={close}
        />
      ) : null}
      {canEdit && mode === 'find' ? (
        <>
          {!found ? (
            <SkeletonList label="Looking for the payment" rows={2} together />
          ) : found.length > 0 ? (
            found.map((c) => <Found key={c.id} e={e} credit={c} h={h} onDone={close} />)
          ) : (
            <Caption>No money has come in that could be this.</Caption>
          )}
          <Button variant="ghost" size="sm" onPress={close}>Close</Button>
        </>
      ) : null}
      {!canEdit || mode ? null : (
        <View style={layout.wrap}>
          {open ? <PillButton label="Find the payment" tone="primary" onPress={find} /> : null}
          <PillButton label="Edit" onPress={() => setMode('edit')} />
          {e.status === 'received' ? null : (
            <PillButton label={open ? 'Stop expecting' : 'Expect again'} disabled={h.busy} onPress={() => void h.update(e, { closed: open })} />
          )}
          <PillButton label="Remove" tone="danger" onPress={remove} />
        </View>
      )}
    </>
  );
}

/** One expected payment, asking about the money that could be it. Opening it shows the rest. */
export function ExpectedRow({ e, h, index, inTransaction }: { e: ExpectedPayment; h: ExpectedPayments; index: number; inTransaction?: boolean }) {
  const canEdit = useCanEdit();
  const [opened, setOpened] = useState(false);
  const open = isOpen(e);
  const suggestion = canEdit && open ? e.suggestion : null;
  const { question, match } = useCreditChoice(e, suggestion, h);
  // The next credit to ask about matters more than the last answer.
  const answer = suggestion ? undefined : h.answers[e.id];
  const { title, text } = answer ? answeredText(e, answer) : { title: expectedTitle(e), text: expectedText(e) };
  const late = lateText(e, todayKey());

  let buttons = null;
  if (answer && canEdit) {
    buttons = (
      <Button key="undo" size="sm" variant="secondary" icon={Undo2} disabled={h.busy} style={[styles.start, styles.onLit]} onPress={() => void h.undo(e)}>
        Undo
      </Button>
    );
  } else if (suggestion) {
    buttons = (
      <>
        {question}
        <View style={layout.columns}>
          <Button size="sm" icon={Check} style={styles.half} disabled={h.busy} onPress={() => void match()}>This is it</Button>
          <Button size="sm" variant="secondary" style={[styles.half, styles.onLit]} disabled={h.busy} onPress={() => void h.refuse(e, suggestion)}>Not this one</Button>
        </View>
      </>
    );
  } else if (canEdit && open && e.follow?.state === 'check') {
    buttons = (
      <Button
        size="sm"
        variant="secondary"
        icon={CalendarPlus}
        disabled={h.busy}
        style={styles.start}
        onPress={() => void h.update(e, { dueDate: nextWeek(todayKey()) })}
      >
        Wait another week
      </Button>
    );
  }

  return (
    <WatchRow
      index={index}
      icon={e.status === 'received' ? CircleCheck : e.status === 'closed' ? CircleSlash : ICONS[e.kind]}
      tone={e.status === 'received' ? 'success' : e.status === 'closed' ? 'neutral' : late ? 'warning' : 'primary'}
      title={title}
      text={text}
      when={!open || suggestion || answer ? undefined : late || (e.dueDate ? `Due ${readableDay(e.dueDate)}` : undefined)}
      late={Boolean(late)}
      asks={Boolean(suggestion || answer)}
      answer={buttons}
      open={opened}
      onToggle={() => setOpened(!opened)}
    >
      <Details e={e} h={h} inTransaction={inTransaction} />
    </WatchRow>
  );
}

const styles = StyleSheet.create({
  start: { alignSelf: 'flex-start' },
  half: { flex: 1, paddingHorizontal: spacing.sm },
  // A lit row has the secondary button's own colour.
  onLit: { backgroundColor: colors.surfaceTertiary },
  found: { gap: spacing.md, padding: spacing.md, borderRadius: radii.md, borderWidth: 1, borderColor: colors.border }
});
