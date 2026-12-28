import { isDay, isLoanNumber } from '../loanRules';
import { layout } from '../../../components/layout';
import { DateField } from '../../../components/DateField';
import { useEffect, useState } from 'react';
import { Alert, Modal, ScrollView, StyleSheet, TextInput, View } from 'react-native';
import { useAppDispatch } from '../../../app/hooks';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ChoiceChips, TextField } from '../../../components/Form';
import { SheetOverlay } from '../../../components/Sheet';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { colors, radii, spacing } from '../../../theme';
import { updateLoanMetadata } from '../store/loanSlice';
import type { LoanMetadata } from '../types';
import { errorText } from '../../../utils/errors';
import { todayKey } from '../../../utils/date';

type InterestCycle = 'due' | 'month';
const interestCycles: { value: InterestCycle; label: string }[] = [
  { value: 'due', label: 'Between EMI dates' },
  { value: 'month', label: 'By calendar month' }
];

export function EditLoanSheet({ loan, onClose }: { loan: LoanMetadata | null; onClose: () => void }) {
  const dispatch = useAppDispatch();
  const [rate, setRate] = useState('');
  const [payment, setPayment] = useState('');
  const [original, setOriginal] = useState('');
  const [start, setStart] = useState('');
  const [firstEmi, setFirstEmi] = useState('');
  const [tracked, setTracked] = useState('');
  const [number, setNumber] = useState('');
  const [cycle, setCycle] = useState<InterestCycle>('due');
  const [picking, setPicking] = useState<'start' | 'firstEmi' | 'tracked' | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!loan) return;
    setRate(String(loan.interestRate));
    setPayment(String(loan.monthlyPayment));
    setOriginal(String(loan.originalBalance));
    setStart(loan.loanStartDate);
    setFirstEmi(loan.firstPaymentDate ?? '');
    setTracked(loan.paymentsFrom ?? '');
    setNumber(loan.accountNumber ?? '');
    setCycle(loan.interestByMonth ? 'month' : 'due');
  }, [loan]);

  const datesValid = isDay(start) && start <= todayKey() && isDay(firstEmi) && firstEmi >= start;
  const save = async () => {
    if (!loan || !datesValid || !isLoanNumber(number)) return;
    const updates = {
      interestRate: Number(rate),
      monthlyPayment: Number(payment.replace(/,/g, '')),
      originalBalance: Number(original.replace(/,/g, ''))
    };
    if (Object.values(updates).some((value) => !Number.isFinite(value) || value < 0)) return;
    const dates = { loanStartDate: start, firstPaymentDate: firstEmi, paymentsFrom: tracked || null };
    const rest = { accountNumber: number.trim(), interestByMonth: cycle === 'month' };
    setSaving(true);
    try {
      await dispatch(updateLoanMetadata({ accountId: loan.accountId, updates: { ...updates, ...dates, ...rest } })).unwrap();
      onClose();
    } catch (err) {
      Alert.alert("Couldn't save the loan", errorText(err));
    } finally {
      setSaving(false);
    }
  };

  const field = (label: string, value: string, set: (text: string) => void, suffix?: string) => (
    <View style={layout.gapSm}>
      <Caption>{label}</Caption>
      <View style={styles.editInputRow}>
        <TextInput
          value={value}
          onChangeText={set}
          keyboardType="decimal-pad"
          style={styles.editInput}
          placeholderTextColor={colors.faint}
        />
        {suffix ? <AppText muted>{suffix}</AppText> : null}
      </View>
    </View>
  );

  return (
    <Modal
      visible={loan !== null}
      transparent
      statusBarTranslucent
      navigationBarTranslucent
      animationType="slide"
      onRequestClose={() => (picking ? setPicking(null) : onClose())}
    >
      <SheetOverlay
        title="Loan details"
        onClose={onClose}
        footer={
          <Button onPress={() => void save()} disabled={saving || !datesValid || !isLoanNumber(number)}>
            {saving ? 'Saving…' : 'Save'}
          </Button>
        }
      >
        <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={styles.editBody}>
          {field('Amount borrowed', original, setOriginal)}
          <DateField label="Disbursed on" value={start} onOpen={() => setPicking('start')} />
          <DateField label="First EMI on" value={firstEmi} onOpen={() => setPicking('firstEmi')} />
          {field('Interest rate at start', rate, setRate, '% a year')}
          {field('EMI at start', payment, setPayment)}
          <TextField
            label="Loan account number (optional)"
            value={number}
            maxLength={40}
            autoComplete="off"
            onChangeText={setNumber}
          />
          <View style={layout.gapSm}>
            <Caption>Interest is counted</Caption>
            <ChoiceChips options={interestCycles} value={cycle} onChange={setCycle} />
          </View>
          <DateField label="EMIs recorded from (optional)" value={tracked} onOpen={() => setPicking('tracked')} placeholder="Not set" />
          {tracked ? (
            <Button variant="ghost" onPress={() => setTracked('')}>
              Clear this date
            </Button>
          ) : null}
          <Caption>
            Enter the amounts from when the loan began, then add later rate changes to its history. Months before your
            first recorded payment assume the EMI was paid. Set the last date only if you also record an older prepayment.
          </Caption>
          {datesValid ? null : (
            <AppText variant="caption" tone="danger">
              Enter both dates. The first EMI can't be before the loan was disbursed.
            </AppText>
          )}
        </ScrollView>
      </SheetOverlay>
      {picking ? (
        <DatePickerOverlay
          title={picking === 'start' ? 'Disbursed on' : picking === 'firstEmi' ? 'First EMI on' : 'EMIs recorded from'}
          value={picking === 'start' ? start : picking === 'firstEmi' ? firstEmi : tracked}
          onSelect={(date) => {
            (picking === 'start' ? setStart : picking === 'firstEmi' ? setFirstEmi : setTracked)(date);
            setPicking(null);
          }}
          onClose={() => setPicking(null)}
        />
      ) : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
  editBody: {
    gap: spacing.lg,
    paddingBottom: spacing.md
  },
  editInputRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 48,
    borderRadius: radii.md,
    paddingHorizontal: spacing.lg,
    backgroundColor: colors.surfaceStrong
  },
  editInput: {
    flex: 1,
    color: colors.text,
    fontSize: 15
  }
});
