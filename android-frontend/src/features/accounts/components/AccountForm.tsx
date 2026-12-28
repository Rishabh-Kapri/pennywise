import { layout } from '../../../components/layout';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { useState } from 'react';
import { Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { ChevronDown } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ChoiceChips, ErrorNote, SwitchRow, TextField } from '../../../components/Form';
import { PickerOverlay, type PickerOption } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { BANK_BRANDS } from '../bankBrands';
import {
  BudgetAccountNames,
  LoanAccountNames,
  TrackingAccountNames,
  accountTypeName,
  type Account,
  type AccountType
} from '../types';
import { useAccountForm } from '../hooks/useAccountForm';
import { BankBadge } from './BankBadge';
import { DeleteAccountOverlay } from './DeleteAccountOverlay';
import { OpeningBalance } from './OpeningBalance';
import { LoanSetupFields } from './LoanSetupFields';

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

/** The picker open over the form. */
type FormPicker = 'bank' | 'budgetStart' | 'loanStart' | 'firstEmi';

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
  const form = useAccountForm(account, (saved) => {
    onSaved?.(saved);
    onClose();
  });
  const { isEdit, fields, update, bank, name, suffixValid, password, saving } = form;
  const [picking, setPicking] = useState<FormPicker | null>(null);
  const [deleting, setDeleting] = useState(false);
  const bankLabel = bank?.name ?? (fields.bankId === NO_BANK ? 'No bank / other' : '');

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
        subtitle={isEdit ? accountTypeName(fields.type) : undefined}
        onClose={onClose}
        size="tall"
        footer={
          <Button disabled={!form.canSave} onPress={() => void form.save()}>
            {saving ? 'Saving…' : isEdit ? 'Save changes' : 'Create account'}
          </Button>
        }
      >
        <ScrollView
          contentContainerStyle={layout.sheetBody}
          keyboardShouldPersistTaps="handled"
          showsVerticalScrollIndicator={false}
        >
          {isEdit ? null : (
            <View style={layout.gapSm}>
              <Caption>Type</Caption>
              <ChoiceChips options={TYPE_OPTIONS} value={fields.type} onChange={(type) => update({ type })} />
            </View>
          )}

          <View style={layout.gapSm}>
            <Caption>Bank</Caption>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={`Bank: ${bankLabel || 'not set'}`}
              style={({ pressed }) => [styles.bankButton, pressed && layout.pressed]}
              onPress={() => setPicking('bank')}
            >
              <BankBadge bank={bank?.id} type={fields.type} size={28} />
              <AppText numberOfLines={1} style={[layout.grow, !bankLabel && layout.textFaint]}>
                {bankLabel || 'Select bank'}
              </AppText>
              <ChevronDown size={16} color={colors.faint} />
            </Pressable>
          </View>

          <View style={layout.columnsMd}>
            <View style={layout.grow}>
              <TextField
                label="Name"
                value={name}
                placeholder="e.g. HDFC Checking"
                maxLength={80}
                onChangeText={(text) => update({ name: text })}
              />
            </View>
            <View style={styles.suffix}>
              <TextField
                label="Last digits"
                value={fields.suffix}
                placeholder="1234"
                keyboardType="number-pad"
                maxLength={6}
                onChangeText={(text) => update({ suffix: text.replace(/\D/g, '') })}
                style={suffixValid ? undefined : styles.invalid}
              />
            </View>
          </View>
          {suffixValid ? null : (
            <AppText variant="caption" tone="danger">
              Last digits are 2 to 6 numbers.
            </AppText>
          )}

          {form.dated ? (
            <OpeningBalance
              isCard={fields.type === 'creditCard'}
              start={fields.start}
              opening={fields.opening}
              amount={form.openingAmount}
              onOpening={(opening) => update({ opening })}
              onPickStart={() => setPicking('budgetStart')}
            />
          ) : null}
          {form.isNewLoan ? (
            <LoanSetupFields loan={form.loan} accountName={name.trim()} onChange={form.updateLoan} onPickDate={setPicking} />
          ) : null}

          <View style={layout.gapSm}>
            <TextField
              label="Statement PDF password"
              value={password.password}
              editable={!password.removing}
              secureTextEntry
              autoComplete="off"
              placeholder={password.hasPassword ? 'Saved · type to replace' : 'Optional'}
              onChangeText={password.setPassword}
            />
            <Caption>Opens statements emailed to you for this account. Stored encrypted and never shown again.</Caption>
          </View>
          {password.hasPassword ? (
            <SwitchRow title="Remove the saved password" value={password.removing} onChange={password.setRemoving} />
          ) : null}

          {isEdit ? (
            <SwitchRow
              title="Closed"
              detail="Hide it from the account list and pickers"
              value={fields.closed}
              onChange={(closed) => update({ closed })}
            />
          ) : null}

          {form.error ? <ErrorNote>{form.error}</ErrorNote> : null}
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

      {picking === 'bank' ? (
        <PickerOverlay
          title="Bank"
          options={bankOptions}
          selectedId={fields.bankId || null}
          onSelect={(id) => {
            update({ bankId: id ?? '' });
            setPicking(null);
          }}
          onClose={() => setPicking(null)}
          searchPlaceholder="Search banks"
        />
      ) : null}
      {picking === 'loanStart' || picking === 'firstEmi' ? (
        <DatePickerOverlay
          title={picking === 'loanStart' ? 'Disbursed on' : 'First EMI date'}
          value={picking === 'loanStart' ? form.loan.start : form.loan.firstEmi}
          onSelect={(date) => {
            form.updateLoan(picking === 'loanStart' ? { start: date } : { firstEmi: date });
            setPicking(null);
          }}
          onClose={() => setPicking(null)}
        />
      ) : null}
      {picking === 'budgetStart' ? (
        <DatePickerOverlay
          value={fields.start}
          onSelect={(start) => {
            update({ start });
            setPicking(null);
          }}
          onClose={() => setPicking(null)}
        />
      ) : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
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
  invalid: {
    borderColor: colors.danger,
    borderWidth: 1
  }
});
