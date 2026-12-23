import { DateField } from '../../loans/screens/DateField';
import { isLoanNumber } from '../../loans/useLoanLinks';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { useEffect, useMemo, useState } from 'react';
import { Modal, Pressable, ScrollView, StyleSheet, ToastAndroid, View } from 'react-native';
import { ChevronDown } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ChoiceChips, ErrorNote, SwitchRow, TextField } from '../../../components/Form';
import { PickerOverlay, type PickerOption } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import { todayKey } from '../../../utils/date';
import { errorMessage } from '../../../utils/errors';
import { fetchAllCategoryGroups, fetchInflowAmount } from '../../category/store/categorySlice';
import { fetchAllLoanMetadata } from '../../loans/store/loanSlice';
import { BANK_BRANDS, getBankBrand } from '../bankBrands';
import { createAccount, updateAccount } from '../store/accountSlice';
import {
  BudgetAccountNames,
  LoanAccountNames,
  TrackingAccountNames,
  accountTypeName,
  isLoanType,
  type Account,
  type AccountType
} from '../types';
import { BankBadge } from './BankBadge';
import { DeleteAccountOverlay } from './DeleteAccountOverlay';

const TYPE_OPTIONS = [...BudgetAccountNames, ...TrackingAccountNames, ...LoanAccountNames].map((item) => ({
  value: item.value as AccountType,
  label: item.name
}));
const NO_BANK = 'none';

const bankOptions: PickerOption[] = [
  ...BANK_BRANDS.map((bank) => ({
    id: bank.id,
    label: bank.name,
    sublabel: bank.short,
    color: bank.color
  })),
  { id: NO_BANK, label: 'No bank / other' }
];

const isAmount = (text: string) => /^\d+(\.\d{0,2})?$/.test(text.trim());

/**
 * Open a new account, or (with `account`) edit one: name, bank, last digits,
 * statement password and closed. The web's AccountFormModal; a loan type also
 * asks for its balance, rate and payment, as the web's LoanAccountForm does.
 */
export function AccountForm({
  account,
  onClose,
  onSaved,
  onDeleted
}: {
  account?: Account;
  onClose: () => void;
  onSaved?: (account: Account) => void;
  onDeleted?: () => void;
}) {
  const dispatch = useAppDispatch();
  const selectedMonth = useAppSelector((state) => state.budgets.selectedMonth);
  const isEdit = Boolean(account?.id);

  const [type, setType] = useState<AccountType>(account?.type ?? 'checking');
  const [bankId, setBankId] = useState(account?.bank || (account ? (getBankBrand(account.name)?.id ?? '') : ''));
  const [suffix, setSuffix] = useState(account?.suffix ?? '');
  const [name, setName] = useState(account?.name ?? '');
  const [nameEdited, setNameEdited] = useState(isEdit);
  const [closed, setClosed] = useState(account?.closed ?? false);
  const [password, setPassword] = useState('');
  const [hasPassword, setHasPassword] = useState(false);
  const [removePassword, setRemovePassword] = useState(false);
  const [loanBalance, setLoanBalance] = useState('');
  const [loanRate, setLoanRate] = useState('');
  const [loanPayment, setLoanPayment] = useState('');
  const [loanStart, setLoanStart] = useState('');
  const [firstEmi, setFirstEmi] = useState('');
  const [loanNumber, setLoanNumber] = useState('');
  const [pickingLoan, setPickingLoan] = useState<'start' | 'firstEmi' | null>(null);
  const [pickingBank, setPickingBank] = useState(false);
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!account?.id) return;
    let live = true;
    apiClient
      .get<{ accountIds: string[] }>('statements/passwords')
      .then((res) => live && setHasPassword((res.accountIds ?? []).includes(account.id!)))
      .catch(() => live && setHasPassword(false));
    return () => {
      live = false;
    };
  }, [account?.id]);

  const bank = getBankBrand(null, bankId);
  const loan = !isEdit && isLoanType(type);
  // "HDFC Credit Card" until the user types their own name
  const suggestedName = bank ? `${bank.short} ${accountTypeName(type)}` : '';
  const shownName = nameEdited ? name : suggestedName;
  const suffixValid = suffix === '' || /^\d{2,6}$/.test(suffix);
  const loanValid =
    !loan ||
    (isAmount(loanBalance) &&
      Number(loanBalance) > 0 &&
      isAmount(loanRate) &&
      isAmount(loanPayment) &&
      Number(loanPayment) > 0 &&
      loanStart !== '' &&
      loanStart <= todayKey() &&
      firstEmi >= loanStart &&
      isLoanNumber(loanNumber));
  const [pickingStart, setPickingStart] = useState(false);
  const [start, setStart] = useState(todayKey);
  const [opening, setOpening] = useState('');
  const dated = !isEdit && ['checking', 'savings', 'creditCard'].includes(type);
  const card = type === 'creditCard';
  const amount = Number(opening) * (card ? -1 : 1);
  const openingValid = /^-?\d+(\.\d{1,2})?$/.test(opening) && Number.isFinite(amount);
  const baseline = dated ? { budgetStartDate: start, budgetOpeningBalance: amount } : {};
  const impact = openingValid
    ? `Ready to Assign changes by ${amount > 0 ? '+' : ''}${amount.toLocaleString('en-IN')}.`
    : 'Enter the balance before the first transaction on this date. Use 0 for a new account.';
  const explanation =
    'Earlier transactions stay in reports and reconciliation without changing your budget. The start date and opening balance are fixed after saving.';
  const canSave = (!dated || (Boolean(start) && openingValid)) && shownName.trim() !== '' && suffixValid && loanValid && !saving;
  const bankLabel = bank?.name ?? (bankId === NO_BANK ? 'No bank / other' : '');

  const typeOptions = useMemo(() => TYPE_OPTIONS, []);

  const saveLoanExtras = async (created: Account) => {
    const balance = Number(loanBalance);
    let categoryId: string | undefined;
    try {
      // a budget category for the payments, like the web's loan form
      const group = await apiClient.post<{ id: string }>('category-groups', {
        name: `${shownName.trim()}: Loan`
      });
      const category = await apiClient.post<{ id: string }>('categories', {
        name: 'Loan Payment',
        categoryGroupId: group.id
      });
      categoryId = category.id;
    } catch {
      // the account exists; the payment category is a nicety
    }
    await apiClient.post('loan-metadata', {
      accountId: created.id,
      interestRate: Number(loanRate),
      originalBalance: balance,
      monthlyPayment: Number(loanPayment),
      loanStartDate: loanStart,
      firstPaymentDate: firstEmi,
      accountNumber: loanNumber.trim(),
      categoryId
    });
    dispatch(fetchAllLoanMetadata());
    if (selectedMonth) dispatch(fetchAllCategoryGroups(selectedMonth));
  };

  const save = async () => {
    if (!canSave) return;
    setSaving(true);
    setError(null);
    try {
      const fields = { name: shownName.trim(), bank: bank?.id ?? '', suffix };
      const saved = account?.id
        ? await dispatch(updateAccount({ id: account.id, edits: { ...fields, closed } })).unwrap()
        : await dispatch(
            createAccount({
              ...fields,
              type,
              ...baseline,
              ...(loan ? { balance: -Math.abs(Number(loanBalance)) } : {})
            })
          ).unwrap();
      if (dated) {
        dispatch(fetchInflowAmount());
        if (selectedMonth) dispatch(fetchAllCategoryGroups(selectedMonth));
      }
      if (loan && saved?.id) await saveLoanExtras(saved);
      if (saved?.id && (password || removePassword)) {
        try {
          await apiClient.put(`statements/passwords/${saved.id}`, {
            password: removePassword ? '' : password
          });
        } catch (err) {
          ToastAndroid.show(
            `The statement password wasn't saved: ${errorMessage(err, 'try again')}`,
            ToastAndroid.LONG
          );
        }
      }
      ToastAndroid.show(isEdit ? 'Account updated' : 'Account created', ToastAndroid.SHORT);
      onSaved?.(saved);
      onClose();
    } catch (err) {
      setError(errorMessage(err, 'Could not save the account.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      visible
      transparent
      statusBarTranslucent
      navigationBarTranslucent
      animationType="slide"
      onRequestClose={onClose}
    >
      <SheetOverlay
        title={isEdit ? 'Edit account' : 'New account'}
        subtitle={isEdit ? accountTypeName(type) : undefined}
        onClose={onClose}
        size="tall"
        footer={
          <Button disabled={!canSave} onPress={() => void save()}>
            {saving ? 'Saving…' : isEdit ? 'Save changes' : 'Create account'}
          </Button>
        }
      >
        <ScrollView
          contentContainerStyle={styles.body}
          keyboardShouldPersistTaps="handled"
          showsVerticalScrollIndicator={false}
        >
          {isEdit ? null : (
            <View style={styles.field}>
              <AppText variant="caption" muted>
                Type
              </AppText>
              <ChoiceChips options={typeOptions} value={type} onChange={setType} />
            </View>
          )}

          <View style={styles.field}>
            <AppText variant="caption" muted>
              Bank
            </AppText>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={`Bank: ${bankLabel || 'not set'}`}
              style={({ pressed }) => [styles.bankButton, pressed && styles.pressed]}
              onPress={() => setPickingBank(true)}
            >
              <BankBadge bank={bank?.id} type={type} size={28} />
              <AppText numberOfLines={1} style={[styles.grow, !bankLabel && styles.placeholder]}>
                {bankLabel || 'Select bank'}
              </AppText>
              <ChevronDown size={16} color={colors.faint} />
            </Pressable>
          </View>

          <View style={styles.row}>
            <View style={styles.grow}>
              <TextField
                label="Name"
                value={shownName}
                placeholder="e.g. HDFC Checking"
                maxLength={80}
                onChangeText={(text) => {
                  setName(text);
                  setNameEdited(true);
                }}
              />
            </View>
            <View style={styles.suffix}>
              <TextField
                label="Last digits"
                value={suffix}
                placeholder="1234"
                keyboardType="number-pad"
                maxLength={6}
                onChangeText={(text) => setSuffix(text.replace(/\D/g, ''))}
                style={suffixValid ? undefined : styles.invalid}
              />
            </View>
          </View>
          {suffixValid ? null : (
            <AppText variant="caption" tone="danger">
              Last digits are 2 to 6 numbers.
            </AppText>
          )}

          {dated ? (
            <View style={styles.field}>
              <AppText>Budget start date</AppText>
              <Pressable style={styles.bankButton} onPress={() => setPickingStart(true)}>
                <AppText>{start}</AppText>
              </Pressable>
              <TextField
                label={card ? 'Amount owed before this date (negative for credit)' : 'Balance before this date'}
                value={opening}
                placeholder="0.00"
                onChangeText={setOpening}
              />
              <AppText variant="caption">{impact}</AppText>
              <AppText variant="caption">{explanation}</AppText>
            </View>
          ) : null}
          {loan ? (
            <>
              <TextField
                label="Loan account number (optional)"
                value={loanNumber}
                maxLength={40}
                autoComplete="off"
                onChangeText={setLoanNumber}
              />
              <TextField
                label="Amount borrowed ₹"
                value={loanBalance}
                placeholder="500000"
                keyboardType="decimal-pad"
                onChangeText={setLoanBalance}
              />
              <DateField label="Disbursed on" value={loanStart} onOpen={() => setPickingLoan('start')} />
              <DateField label="First EMI on" value={firstEmi} onOpen={() => setPickingLoan('firstEmi')} />
              <View style={styles.row}>
                <View style={styles.grow}>
                  <TextField
                    label="Rate at start (% a year)"
                    value={loanRate}
                    placeholder="9.5"
                    keyboardType="decimal-pad"
                    onChangeText={setLoanRate}
                  />
                </View>
                <View style={styles.grow}>
                  <TextField
                    label="EMI at start ₹"
                    value={loanPayment}
                    placeholder="12000"
                    keyboardType="decimal-pad"
                    onChangeText={setLoanPayment}
                  />
                </View>
              </View>
              <AppText variant="caption" muted>
                A “{shownName.trim() || 'Loan'}: Loan” category group is added to the budget for the payments. Add later rate changes from the Loans screen.
              </AppText>
            </>
          ) : null}

          <View style={styles.field}>
            <TextField
              label="Statement PDF password"
              value={password}
              editable={!removePassword}
              secureTextEntry
              autoComplete="off"
              placeholder={hasPassword ? 'Saved · type to replace' : 'Optional'}
              onChangeText={setPassword}
            />
            <AppText variant="caption" muted>
              Opens statements emailed to you for this account. Stored encrypted and never shown again.
            </AppText>
          </View>
          {hasPassword ? (
            <SwitchRow title="Remove the saved password" value={removePassword} onChange={setRemovePassword} />
          ) : null}

          {isEdit ? (
            <SwitchRow
              title="Closed"
              detail="Hide it from the account list and pickers"
              value={closed}
              onChange={setClosed}
            />
          ) : null}

          {error ? <ErrorNote>{error}</ErrorNote> : null}
          {isEdit ? (
            <Button variant="danger" disabled={saving} onPress={() => setDeleting(true)}>
              Delete account
            </Button>
          ) : null}
        </ScrollView>
      </SheetOverlay>

      {deleting && account ? (
        <DeleteAccountOverlay
          account={account}
          onBack={() => setDeleting(false)}
          onClose={onClose}
          onDeleted={() => {
            onClose();
            onDeleted?.();
          }}
        />
      ) : null}

      {pickingBank ? (
        <PickerOverlay
          title="Bank"
          options={bankOptions}
          selectedId={bankId || null}
          onSelect={(id) => {
            setBankId(id ?? '');
            setPickingBank(false);
          }}
          onClose={() => setPickingBank(false)}
          searchPlaceholder="Search banks"
        />
      ) : null}
      {pickingLoan ? (
        <DatePickerOverlay
          title={pickingLoan === 'start' ? 'Disbursed on' : 'First EMI date'}
          value={pickingLoan === 'start' ? loanStart : firstEmi}
          onSelect={(date) => {
            (pickingLoan === 'start' ? setLoanStart : setFirstEmi)(date);
            setPickingLoan(null);
          }}
          onClose={() => setPickingLoan(null)}
        />
      ) : null}
      {pickingStart ? (
        <DatePickerOverlay
          value={start}
          onSelect={(date) => {
            setStart(date);
            setPickingStart(false);
          }}
          onClose={() => setPickingStart(false)}
        />
      ) : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
  body: {
    gap: spacing.lg,
    paddingBottom: spacing.lg
  },
  field: {
    gap: spacing.sm
  },
  row: {
    flexDirection: 'row',
    gap: spacing.md
  },
  grow: {
    flex: 1,
    minWidth: 0
  },
  suffix: {
    width: 110
  },
  bankButton: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    minHeight: 48,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md
  },
  placeholder: {
    color: colors.faint
  },
  invalid: {
    borderColor: colors.danger,
    borderWidth: 1
  },
  pressed: {
    opacity: 0.7
  }
});
