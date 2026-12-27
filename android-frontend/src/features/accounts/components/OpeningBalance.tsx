import { layout } from '../../../components/layout';
import { Pressable, StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { TextField } from '../../../components/Form';
import { colors, radii, spacing } from '../../../theme';

const EXPLANATION =
  'Earlier transactions stay in reports and reconciliation without changing your budget. The start date and opening balance are fixed after saving.';

/** The day a new account starts to count in the budget, and what it held then. */
export function OpeningBalance({
  isCard,
  start,
  opening,
  amount,
  onOpening,
  onPickStart
}: {
  isCard: boolean;
  start: string;
  opening: string;
  /** `opening` as it reaches the budget; null while it isn't a number */
  amount: number | null;
  onOpening: (opening: string) => void;
  onPickStart: () => void;
}) {
  const impact =
    amount !== null
      ? `Ready to Assign changes by ${amount > 0 ? '+' : ''}${amount.toLocaleString('en-IN')}.`
      : 'Enter the balance before the first transaction on this date. Use 0 for a new account.';

  return (
    <View style={layout.gapSm}>
      <AppText>Budget start date</AppText>
      <Pressable style={styles.bankButton} onPress={onPickStart}>
        <AppText>{start}</AppText>
      </Pressable>
      <TextField
        label={isCard ? 'Amount owed before this date (negative for credit)' : 'Balance before this date'}
        value={opening}
        placeholder="0.00"
        onChangeText={onOpening}
      />
      <AppText variant="caption">{impact}</AppText>
      <AppText variant="caption">{EXPLANATION}</AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  bankButton: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    minHeight: 48,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md
  }
});
