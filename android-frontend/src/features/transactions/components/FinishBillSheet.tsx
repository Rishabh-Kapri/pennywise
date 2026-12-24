import { useState } from 'react';
import { Alert, Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { useAppSelector } from '../../../app/hooks';
import { AmountSheetBody } from '../../../components/AmountKeypad';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { PickerOverlay } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { formatDayMonthYear } from '../../../utils/date';
import { DocumentViewer } from '../../documents/components/DocumentViewer';
import { FormRow, TextAction } from '../../jobs/components/ReviewParts';
import { useReviewChoices } from '../../jobs/hooks/useReviewChoices';
import { billForm, billSplit, finishBill, type Bill, type BillForm } from '../bill';
import type { Bills } from '../hooks/useBills';
import { rupees } from '../split';
import { paidFrom } from './AddBillSheet';

type Overlay = 'payee' | 'category' | 'account' | 'amount' | 'date' | null;

const today = () => {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
};

/** What was read off a bill, to check and complete. */
export function FinishBillSheet({ bill, bills, onClose }: { bill: Bill; bills: Bills; onClose: () => void }) {
  const choices = useReviewChoices();
  const accounts = paidFrom(useAppSelector((state) => state.accounts.allAccounts));
  const [form, setForm] = useState<BillForm>(() => billForm(bill));
  const [overlay, setOverlay] = useState<Overlay>(null);
  const [viewing, setViewing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pick = (patch: Partial<BillForm>) => {
    setForm((current) => ({ ...current, ...patch }));
    setError(null);
    setOverlay(null);
  };
  const split = billSplit(bill, form);
  const amount = Number(form.amount);

  const run = async (work: Promise<boolean>) => {
    setBusy(true);
    if (await work) onClose();
    else setBusy(false);
  };
  const add = () => {
    const body = finishBill(bill, form);
    if (typeof body === 'string') setError(body);
    else void run(bills.finish(bill.id, body));
  };
  const discard = () =>
    Alert.alert('Discard this bill?', 'Its file is deleted too.', [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Discard', style: 'destructive', onPress: () => void run(bills.clear(bill.id)) }
    ]);

  return (
    <Modal
      visible
      transparent
      statusBarTranslucent
      navigationBarTranslucent
      animationType="slide"
      onRequestClose={() => (overlay ? setOverlay(null) : onClose())}
    >
      <SheetOverlay
        title="Finish this bill"
        onClose={onClose}
        footer={
          <View>
            {error ? <AppText variant="caption" tone="danger" style={styles.error}>{error}</AppText> : null}
            <Button disabled={busy} onPress={add}>{busy ? 'Working…' : 'Add transaction'}</Button>
            <View style={styles.actions}>
              <TextAction onPress={() => setViewing(true)}>View bill</TextAction>
              <TextAction disabled={busy} onPress={() => void run(bills.readAgain(bill.id))}>Read again</TextAction>
              <TextAction tone="danger" disabled={busy} onPress={discard}>Discard</TextAction>
            </View>
          </View>
        }
      >
        <ScrollView contentContainerStyle={styles.body} showsVerticalScrollIndicator={false}>
          {bill.problem ? <AppText variant="caption">{bill.problem}</AppText> : null}
          {bill.payments?.length ? (
            <View style={styles.payments}>
              <AppText weight="medium">Is it one of these?</AppText>
              {bill.payments.map((payment) => (
                <Pressable
                  key={payment.id}
                  accessibilityRole="button"
                  accessibilityLabel={`Attach to ${payment.payee}, ${rupees(payment.amount)}`}
                  disabled={busy}
                  style={({ pressed }) => [styles.payment, pressed && styles.pressed]}
                  onPress={() => void run(bills.finish(bill.id, { transactionId: payment.id }))}
                >
                  <View style={styles.flex}>
                    <AppText numberOfLines={1}>{`${payment.payee || 'No payee'}, ${rupees(payment.amount)}`}</AppText>
                    <AppText variant="caption" muted>
                      {`${formatDayMonthYear(payment.date)}${payment.hasDocuments ? ' · has a receipt' : ''}`}
                    </AppText>
                  </View>
                  <AppText variant="caption" tone="primary" weight="semibold">Attach here</AppText>
                </Pressable>
              ))}
              <AppText weight="medium">Or add it as a new transaction</AppText>
            </View>
          ) : null}
          <View>
            <FormRow label="Paid to" value={form.payeeName} divider={false} onPress={() => setOverlay('payee')} />
            <FormRow label="Amount" value={amount ? rupees(amount) : undefined} placeholder="Enter" onPress={() => setOverlay('amount')} />
            <FormRow label="Date" value={form.date ? formatDayMonthYear(form.date) : undefined} onPress={() => setOverlay('date')} />
            <FormRow
              label="Category"
              value={
                choices.categories.find((c) => c.id === form.categoryId)?.name ??
                (split ? `Split over ${split.length} categories` : undefined)
              }
              onPress={() => setOverlay('category')}
            />
            <FormRow label="Paid from" value={accounts.find((a) => a.id === form.accountId)?.name} onPress={() => setOverlay('account')} />
          </View>
        </ScrollView>
      </SheetOverlay>

      {overlay === 'payee' ? (
        <PickerOverlay
          title="Paid to"
          options={choices.payeeOptions}
          selectedId={form.payeeName}
          searchPlaceholder="Search or type a new payee"
          onSelect={(name) => pick({ payeeName: name ?? '' })}
          onCreate={(name) => pick({ payeeName: name })}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'category' ? (
        <PickerOverlay
          title="Category"
          options={choices.categoryOptions}
          selectedId={form.categoryId}
          clearLabel={split ? `Split over ${split.length} categories` : undefined}
          onSelect={(id) => pick({ categoryId: id ?? '' })}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'account' ? (
        <PickerOverlay
          title="Paid from"
          options={accounts.map((a) => ({ id: a.id as string, label: a.name }))}
          selectedId={form.accountId}
          onSelect={(id) => pick({ accountId: id ?? '' })}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'amount' ? (
        <SheetOverlay title="Amount" onClose={() => setOverlay(null)}>
          <AmountSheetBody initialValue={amount || 0} onSave={(value) => pick({ amount: String(Math.abs(value)) })} />
        </SheetOverlay>
      ) : null}
      {overlay === 'date' ? (
        <DatePickerOverlay value={form.date || today()} onSelect={(date) => pick({ date })} onClose={() => setOverlay(null)} />
      ) : null}
      {viewing ? (
        <DocumentViewer
          doc={{
            id: bill.id,
            fileName: bill.mimeType === 'application/pdf' ? 'bill.pdf' : 'bill.jpg',
            mimeType: bill.mimeType,
            contentPath: `receipts/${bill.id}/file`
          }}
          title="Bill"
          onClose={() => setViewing(false)}
        />
      ) : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, minWidth: 0 },
  body: { gap: spacing.md },
  error: { paddingBottom: spacing.sm },
  actions: { flexDirection: 'row' },
  payments: { gap: spacing.sm },
  payment: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    padding: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong
  },
  pressed: { opacity: 0.7 }
});
