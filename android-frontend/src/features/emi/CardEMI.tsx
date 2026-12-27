import { useCanEdit } from '../sharing/useCanEdit';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { useAppDispatch } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { PillButton, SwitchRow, TextField } from '../../components/Form';
import { colors, radii, spacing } from '../../theme';
import { formatCurrency, formatDayMonthYear } from '../../utils/date';
import { DateField } from '../loans/screens/DateField';
import { fetchAllTransactions } from '../transactions/store/transactionSlice';
import { emiRemaining, emiSpending, readEMI, useEMIPlans, type EMIPlan, type EMIPlanInput, type EMIPlans } from './useEMIPlans';

function EMIForm({
  from,
  busy,
  onSave,
  onCancel
}: {
  from?: EMIPlan;
  busy: boolean;
  onSave: (input: EMIPlanInput) => Promise<boolean>;
  onCancel: () => void;
}) {
  const [months, setMonths] = useState(from ? String(from.months) : '');
  const [instalment, setInstalment] = useState(from ? String(from.instalment) : '');
  const [firstDate, setFirstDate] = useState(from?.firstDate ?? '');
  const input = readEMI(months, instalment, firstDate);
  const save = async () => {
    if (input && (await onSave(input))) onCancel();
  };
  return (
    <View style={styles.block}>
      <TextField label="Months" keyboardType="number-pad" value={months} onChangeText={setMonths} />
      <TextField label="Monthly instalment ₹" keyboardType="decimal-pad" value={instalment} onChangeText={setInstalment} />
      <DateField label="First instalment" value={firstDate} onChange={setFirstDate} />
      <Button disabled={busy || !input} onPress={() => void save()}>
        Save
      </Button>
      <Button variant="ghost" onPress={onCancel}>
        Cancel
      </Button>
    </View>
  );
}

function Entry({ text, date, action, busy, onPress }: { text: string; date: string; action: string; busy: boolean; onPress: () => void }) {
  const canEdit = useCanEdit();
  return (
    <View style={styles.row}>
      <View style={styles.grow}>
        <AppText tabular>{text}</AppText>
        <AppText variant="caption" muted>
          {formatDayMonthYear(date)}
        </AppText>
      </View>
      {canEdit && <PillButton label={action} disabled={busy} onPress={onPress} />}
    </View>
  );
}

function EMICard({ plan, h }: { plan: EMIPlan; h: EMIPlans }) {
  const canEdit = useCanEdit();
  const [editing, setEditing] = useState(false);
  const [open, setOpen] = useState(false);
  const [useCategory, setUseCategory] = useState(true);
  const missing = plan.status === 'credit_missing';
  return (
    <Card style={styles.block}>
      <View style={styles.row}>
        <AppText weight="medium" style={styles.grow}>
          {plan.purchase.payee || 'Card purchase'}
        </AppText>
        <AppText tabular>{formatCurrency(plan.remaining)} left</AppText>
      </View>
      <AppText variant="caption" muted>
        {plan.months} × {formatCurrency(plan.instalment)} from {formatDayMonthYear(plan.firstDate)} · {plan.purchase.account}
      </AppText>
      <View style={styles.track}>
        <View style={[styles.fill, { width: `${Math.min(100, (plan.paid / plan.total) * 100)}%` }]} />
      </View>
      <AppText variant="caption" muted={!missing} tone={missing ? 'danger' : undefined}>
        {emiSpending(plan)}
      </AppText>
      {canEdit && plan.creditCandidates.length ? (
        <>
          <AppText variant="caption" muted>
            Is this the bank’s EMI credit? It could also be a refund.
          </AppText>
          <SwitchRow title={plan.purchase.categoryParts ? 'Split it like the purchase, so the two cancel out' : 'Use the purchase’s category, so the two cancel out'} value={useCategory} onChange={setUseCategory} />
          {plan.creditCandidates.map((c) => (
            <Entry
              key={c.id}
              text={formatCurrency(c.amount)}
              date={c.date}
              action="This is the credit"
              busy={h.busy}
              onPress={() => void h.confirmCredit(plan, c.id, useCategory)}
            />
          ))}
        </>
      ) : null}
      {open && plan.credit ? (
        <Entry
          text={`Credit ${formatCurrency(plan.credit.amount)}`}
          date={plan.credit.date}
          action="Not the credit"
          busy={h.busy}
          onPress={() => void h.unlinkCredit(plan)}
        />
      ) : null}
      {open
        ? plan.instalments.map((i) => (
            <Entry
              key={i.id}
              text={formatCurrency(-i.amount)}
              date={i.date}
              action="Not an instalment"
              busy={h.busy}
              onPress={() => void h.unlinkInstalment(plan, i.id)}
            />
          ))
        : null}
      {canEdit && editing ? (
        <EMIForm from={plan} busy={h.busy} onSave={(input) => h.save(plan.purchase.id, input)} onCancel={() => setEditing(false)} />
      ) : (
        <View style={styles.actions}>
          {plan.credit || plan.instalments.length ? (
            <PillButton label={open ? 'Hide entries' : 'Show entries'} onPress={() => setOpen(!open)} />
          ) : null}
          {canEdit && (
            <>
            <PillButton label="Edit" onPress={() => setEditing(true)} />
            <PillButton label="Not an EMI" disabled={h.busy} onPress={() => void h.remove(plan)} />
            </>
          )}
        </View>
      )}
    </Card>
  );
}

function Failed({ h }: { h: EMIPlans }) {
  return h.error ? (
    <Button variant="ghost" size="sm" onPress={h.retry}>
      {h.error + ' Retry'}
    </Button>
  ) : null;
}

/** In a card transaction's details: the EMI it was converted to or belongs to. */
export function CardEMI({ id, canConvert }: { id: string; canConvert: boolean }) {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const h = useEMIPlans(id, () => void dispatch(fetchAllTransactions({})));
  const [adding, setAdding] = useState(false);
  const none = h.plans?.length === 0;
  if (none && (!canEdit || !canConvert)) return null;
  return (
    <View style={{ gap: spacing.sm }}>
      {none && !adding ? (
        <Button variant="ghost" size="sm" onPress={() => setAdding(true)}>
          Converted to EMI
        </Button>
      ) : null}
      {none && adding ? (
        <Card>
          <EMIForm busy={h.busy} onSave={(input) => h.save(id, input)} onCancel={() => setAdding(false)} />
        </Card>
      ) : null}
      {h.plans?.map((p) => <EMICard key={p.id} plan={p} h={h} />)}
      <Failed h={h} />
    </View>
  );
}

/** What is still committed on card EMIs, under Upcoming bills. */
export function CardEMIList() {
  const h = useEMIPlans();
  const [past, setPast] = useState(false);
  const open = h.plans?.filter((p) => p.remaining > 0) ?? [];
  const done = h.plans?.filter((p) => p.remaining <= 0) ?? [];
  if (!h.plans?.length) return <Failed h={h} />;
  return (
    <>
      <View style={styles.row}>
        <AppText style={styles.grow}>Card EMIs</AppText>
        <AppText variant="caption" muted>
          {formatCurrency(emiRemaining(open))} still to pay
        </AppText>
      </View>
      {open.map((p) => (
        <EMICard key={p.id} plan={p} h={h} />
      ))}
      {done.length ? (
        <Button variant="ghost" size="sm" onPress={() => setPast(!past)}>
          {past ? 'Hide finished EMIs' : `Show ${done.length} finished`}
        </Button>
      ) : null}
      {past ? done.map((p) => <EMICard key={p.id} plan={p} h={h} />) : null}
      <Failed h={h} />
    </>
  );
}

const styles = StyleSheet.create({
  block: { gap: spacing.md },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  grow: { flex: 1, minWidth: 0 },
  actions: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },
  track: { height: 4, borderRadius: radii.full, backgroundColor: colors.surfaceStrong, overflow: 'hidden' },
  fill: { height: '100%', backgroundColor: colors.primary }
});
