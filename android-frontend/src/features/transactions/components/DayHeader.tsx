import { StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';
import { AppText } from '../../../components/AppText';
import { colors, spacing } from '../../../theme';
import { formatRelativeDay, formatSignedCurrency } from '../../../utils/date';

/** The date over a day's transactions, a rule, and the day's total when given. */
export function DayHeader({ date, total = 0, style }: { date: string; total?: number; style?: StyleProp<ViewStyle> }) {
  return (
    <View style={[styles.dayHeader, style]}>
      <AppText variant="caption" tone="faint">
        {formatRelativeDay(date)}
      </AppText>
      <View style={styles.dayRule} />
      {Math.round(total) !== 0 ? (
        <AppText variant="caption" tone="faint" tabular>
          {formatSignedCurrency(total, true)}
        </AppText>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  dayHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingHorizontal: spacing.xs,
    paddingTop: spacing.md,
    paddingBottom: spacing.sm
  },
  dayRule: {
    flex: 1,
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.borderLight
  }
});
