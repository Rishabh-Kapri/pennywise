import { useState } from 'react';
import { Modal, ScrollView, StyleSheet, View } from 'react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ChoiceChips, ErrorNote, PillButton, SwitchRow, TextField } from '../../../components/Form';
import { PickerField } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { spacing } from '../../../theme';
import { formatShortDate } from '../../../utils/date';
import { errorMessage } from '../../../utils/errors';
import { evaluateAmount } from '../../../utils/expression';
import { usePickerOptions } from '../../transactions/usePickerOptions';
import { createRecurringTransaction, selectRecurringSaving, updateRecurringTransaction } from '../store/recurringSlice';
import { describeSchedule } from '../types';
import { toDraft, type FormPatch, type RuleForm } from '../ruleForm';
import { RulePickers, type RulePicker } from './RulePickers';
import { RuleAmountField } from './RuleAmountField';

const FREQUENCIES = [
  { value: 'DAILY', label: 'Days' },
  { value: 'WEEKLY', label: 'Weeks' },
  { value: 'MONTHLY', label: 'Months' },
  { value: 'YEARLY', label: 'Years' }
] as const;

const MODES = [
  { value: 'create', label: 'Add the transaction' },
  { value: 'track', label: 'Wait for the payment' }
] as const;

function RuleIntervalField({
  form,
  onChange,
  onFocus
}: {
  form: RuleForm;
  onChange: FormPatch;
  onFocus: () => void;
}) {
  return (
    <View style={layout.gapSm}>
      <AppText variant="label" tone="faint">
        Repeats every
      </AppText>
      <View style={layout.rowSm}>
        <TextField
          value={form.intervalCount}
          onChangeText={(intervalCount) => onChange({ intervalCount: intervalCount.replace(/\D/g, '') })}
          keyboardType="number-pad"
          accessibilityLabel="Interval"
          style={styles.intervalInput}
          onFocus={onFocus}
        />
        <View style={layout.grow}>
          <ChoiceChips options={FREQUENCIES} value={form.frequency} onChange={(frequency) => onChange({ frequency })} />
        </View>
      </View>
      <Caption>{describeSchedule(form.frequency, Math.max(1, Number(form.intervalCount) || 1))}</Caption>
    </View>
  );
}

/** What only a payment out can have: waiting for the bank payment, autopay, subscription. */
function OutflowOptions({ form, onChange }: { form: RuleForm; onChange: FormPatch }) {
  return (
    <>
      <View style={layout.gapSm}>
        <AppText variant="label" tone="faint">
          When it's due
        </AppText>
        <ChoiceChips options={MODES} value={form.mode} onChange={(mode) => onChange({ mode })} />
        <Caption>
          {form.mode === 'track'
            ? 'Use this when the bank payment already reaches Pennywise. It shows in Upcoming bills and is counted once.'
            : 'Pennywise adds the transaction itself on that day.'}
        </Caption>
      </View>
      {form.mode === 'track' ? (
        <SwitchRow title="Taken automatically" value={form.autopay} onChange={(autopay) => onChange({ autopay })} />
      ) : null}
      <SwitchRow
        title="Subscription"
        value={form.subscription}
        onChange={(subscription) => onChange({ subscription })}
      />
    </>
  );
}

export function RuleEditor({
  initial,
  editingId,
  onClose
}: {
  initial: RuleForm;
  editingId: string | null;
  onClose: () => void;
}) {
  const dispatch = useAppDispatch();
  const saving = useAppSelector(selectRecurringSaving);
  const { accountOptions, allPayeeOptions, categoryOptions } = usePickerOptions();
  const [form, setForm] = useState(initial);
  const [overlay, setOverlay] = useState<RulePicker | null>(null);
  const [keypadOpen, setKeypadOpen] = useState(!editingId);
  const [error, setError] = useState<string | null>(null);
  const update = (patch: Partial<RuleForm>) => setForm((current) => ({ ...current, ...patch }));

  const amount = evaluateAmount(form.amount);
  const valid = form.name.trim() !== '' && Boolean(form.accountId) && Boolean(form.payeeId) && amount !== null && amount !== 0;
  const nameOf = (options: { id: string; label: string }[], id: string | null) =>
    options.find((option) => option.id === id)?.label;

  const save = async () => {
    const draft = toDraft(form);
    try {
      if (editingId) {
        await dispatch(updateRecurringTransaction({ id: editingId, draft })).unwrap();
      } else {
        await dispatch(createRecurringTransaction(draft)).unwrap();
      }
      onClose();
    } catch (err) {
      setError(errorMessage(err, "Couldn't save the recurring transaction."));
    }
  };

  return (
    <Modal visible transparent statusBarTranslucent navigationBarTranslucent animationType="slide" onRequestClose={onClose}>
      <SheetOverlay
        title={editingId ? 'Edit recurring' : 'New recurring'}
        onClose={onClose}
        size="tall"
        footer={
          <Button disabled={!valid || saving} onPress={() => void save()}>
            {saving ? 'Saving…' : editingId ? 'Save changes' : 'Create'}
          </Button>
        }
      >
        <ScrollView contentContainerStyle={layout.sheetBody} keyboardShouldPersistTaps="handled">
          <TextField
            label="Name"
            value={form.name}
            onChangeText={(name) => update({ name })}
            placeholder="Rent, Netflix, Salary…"
            onFocus={() => setKeypadOpen(false)}
          />

          <RuleAmountField form={form} open={keypadOpen} onOpen={setKeypadOpen} onChange={update} />

          <PickerField label="Account" value={nameOf(accountOptions, form.accountId)} placeholder="Choose account" onPress={() => setOverlay('account')} />
          <PickerField label="Payee" value={nameOf(allPayeeOptions, form.payeeId)} placeholder="Choose payee" onPress={() => setOverlay('payee')} />
          <PickerField label="Category" value={nameOf(categoryOptions, form.categoryId)} placeholder="Uncategorized" onPress={() => setOverlay('category')} />

          <RuleIntervalField form={form} onChange={update} onFocus={() => setKeypadOpen(false)} />

          <PickerField label="Next date" value={form.nextDate ? formatShortDate(form.nextDate) : null} onPress={() => setOverlay('nextDate')} />
          <View style={styles.endRow}>
            <View style={layout.grow}>
              <PickerField
                label="End date"
                value={form.endDate ? formatShortDate(form.endDate) : null}
                placeholder="Never"
                onPress={() => setOverlay('endDate')}
              />
            </View>
            {form.endDate ? <PillButton label="Clear" onPress={() => update({ endDate: '' })} /> : null}
          </View>

          <TextField
            label="Note"
            value={form.note}
            onChangeText={(note) => update({ note })}
            placeholder="Added to each transaction it creates"
            onFocus={() => setKeypadOpen(false)}
          />

          {form.direction === 'outflow' ? <OutflowOptions form={form} onChange={update} /> : null}

          <SwitchRow
            title="Paused"
            detail="A paused rule creates nothing until you resume it."
            value={form.paused}
            onChange={(paused) => update({ paused })}
          />

          {error ? <ErrorNote>{error}</ErrorNote> : null}
        </ScrollView>
      </SheetOverlay>

      {overlay ? <RulePickers overlay={overlay} form={form} onChange={update} onClose={() => setOverlay(null)} /> : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
  intervalInput: {
    width: 56,
    textAlign: 'center'
  },
  endRow: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: spacing.sm
  }
});
