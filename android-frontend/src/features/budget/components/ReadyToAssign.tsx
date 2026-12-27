import { layout } from '../../../components/layout';
import { StyleSheet, View } from 'react-native';
import { CheckCircle2, TriangleAlert } from 'lucide-react-native';
import { Hatch } from '../../../components/Hatch';
import { AppText } from '../../../components/AppText';
import { formatCurrency } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';

/** Money in the budget that no category has yet; below zero, more was assigned than there is. */
export function ReadyToAssign({ amount, monthLabel }: { amount: number; monthLabel: string }) {
  const over = amount < 0;
  const done = amount === 0;

  return (
    <View style={styles.hero}>
      <Hatch color={colors.onHero} gap={9} opacity={0.05} />
      <View style={[styles.heroChip, over && styles.heroChipOver]}>
        {over ? <TriangleAlert size={12} color={colors.heroNegative} /> : done ? <CheckCircle2 size={12} color={colors.heroPositive} /> : null}
        <AppText variant="caption" weight="semibold" style={layout.textOnHero}>
          {over ? 'Assigned more than you have' : done ? 'Every rupee has a job' : 'Ready to assign'}
        </AppText>
      </View>
      <AppText
        variant="display"
        tabular
        style={[layout.textOnHero, over && { color: colors.heroNegative }]}
        numberOfLines={1}
        adjustsFontSizeToFit
      >
        {formatCurrency(amount)}
      </AppText>
      <AppText variant="caption" style={layout.textOnHeroMuted}>
        {monthLabel}
      </AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  hero: {
    alignItems: 'center',
    gap: spacing.xs,
    borderRadius: radii.xl,
    backgroundColor: colors.hero,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.heroBorder,
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.lg,
    overflow: 'hidden'
  },
  heroChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    borderRadius: radii.full,
    backgroundColor: colors.heroControl,
    paddingHorizontal: spacing.md,
    paddingVertical: 5
  },
  heroChipOver: {
    backgroundColor: 'rgba(255, 138, 138, 0.18)'
  }
});
