import { Pressable, StyleSheet, View } from 'react-native';
import { X } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { Hatch } from '../../../components/Hatch';
import { AppText } from '../../../components/AppText';
import { formatCurrency } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';
import type { TransactionTotals } from '../hooks/useTransactionPages';

/** What the filters add up to, and the way to drop them all. */
export function FilteredTotal({ totals, onClear }: { totals: TransactionTotals | null; onClear: () => void }) {
  const net = totals ? totals.inflow - totals.outflow : 0;

  return (
    <View style={styles.scopeCard}>
      <Hatch color={colors.onHero} gap={9} opacity={0.05} />
      <View style={layout.growTight}>
        <AppText variant="caption" style={layout.textOnHeroMuted} numberOfLines={1}>
          Filtered total
        </AppText>
        <AppText
          variant="title"
          tabular
          style={net < 0 ? styles.heroNegative : layout.textOnHero}
          numberOfLines={1}
          adjustsFontSizeToFit
        >
          {totals ? formatCurrency(net) : '…'}
        </AppText>
        {totals ? (
          <>
            <View style={styles.totalsRow}>
              <AppText variant="caption" tabular style={styles.heroPositive}>
                {`In +${formatCurrency(totals.inflow)}`}
              </AppText>
              <AppText variant="caption" tabular style={styles.heroNegative}>
                {`Out −${formatCurrency(totals.outflow)}`}
              </AppText>
              {totals.rewardPoints !== undefined ? (
                <AppText variant="caption" tabular style={layout.textWarning}>
                  {`${totals.rewardPoints < 0 ? '−' : '+'}${formatCurrency(Math.abs(totals.rewardPoints)).replace('₹', '')} pts`}
                </AppText>
              ) : null}
            </View>
            <AppText variant="caption" style={layout.textOnHeroMuted}>
              {`${totals.count} ${totals.count === 1 ? 'transaction' : 'transactions'}${
                totals.rewardPoints !== undefined ? ` · points from the ${totals.rewardPointsCount ?? 0} on a card statement` : ''
              }`}
            </AppText>
          </>
        ) : null}
      </View>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Clear filters"
        hitSlop={8}
        style={({ pressed }) => [styles.scopeClose, pressed && layout.pressed]}
        onPress={onClear}
      >
        <X size={16} color={colors.onHero} />
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  heroPositive: {
    color: colors.heroPositive
  },
  heroNegative: {
    color: colors.heroNegative
  },
  totalsRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    columnGap: spacing.md,
    rowGap: 2,
    marginTop: 2
  },
  scopeCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    borderRadius: radii.lg,
    backgroundColor: colors.hero,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.heroBorder,
    padding: 14,
    overflow: 'hidden'
  },
  scopeClose: {
    width: 34,
    height: 34,
    borderRadius: 17,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.heroControl
  }
});
