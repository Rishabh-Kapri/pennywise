import { Pressable, StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AmountKeypad, ExpressionPreview, pressKey } from '../../../components/AmountKeypad';
import { AppText } from '../../../components/AppText';
import { ChoiceChips } from '../../../components/Form';
import { colors, radii, spacing } from '../../../theme';
import { evaluateAmount } from '../../../utils/expression';
import type { FormPatch, RuleForm } from '../ruleForm';

const DIRECTIONS = [
  { value: 'outflow', label: 'Outflow' },
  { value: 'inflow', label: 'Inflow' }
] as const;

export function RuleAmountField({
  form,
  open,
  onOpen,
  onChange
}: {
  form: RuleForm;
  open: boolean;
  onOpen: (open: boolean) => void;
  onChange: FormPatch;
}) {
  const commit = () => {
    const amount = evaluateAmount(form.amount);
    if (amount !== null) onChange({ amount: String(Math.abs(amount)) });
    onOpen(false);
  };

  return (
    <View style={layout.gapSm}>
      <AppText variant="label" tone="faint">
        Amount
      </AppText>
      <ChoiceChips options={DIRECTIONS} value={form.direction} onChange={(direction) => onChange({ direction })} />
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Amount"
        onPress={() => onOpen(!open)}
        style={[styles.amountBox, open && styles.amountBoxActive]}
      >
        <AppText variant="heading" tone={form.direction === 'inflow' ? 'success' : undefined}>
          {form.direction === 'inflow' ? '+' : '−'}₹
        </AppText>
        <View style={layout.grow}>
          <ExpressionPreview expression={form.amount} />
        </View>
      </Pressable>
      {open ? (
        <AmountKeypad onKey={(key) => onChange({ amount: pressKey(form.amount, key) })} onDone={commit} />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  amountBox: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 52,
    paddingHorizontal: spacing.lg,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong
  },
  amountBoxActive: {
    borderWidth: 1,
    borderColor: colors.primary
  }
});
