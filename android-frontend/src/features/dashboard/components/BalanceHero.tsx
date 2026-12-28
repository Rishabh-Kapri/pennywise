import { Pressable, StyleSheet, View } from 'react-native';
import { ArrowDown, ArrowUp, CheckCircle2, ChevronRight, TriangleAlert } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Hatch } from '../../../components/Hatch';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency, formatDayMonth, formatSignedCurrency } from '../../../utils/date';
import type { Balance } from '../useBalance';

/** Ready-to-assign state as a chip on the hero card. */
function ReadyChip({ onPress }: { onPress: () => void }) {
  const inflowAmount = useAppSelector((state) => state.categories.inflowAmount);
  const loaded = useAppSelector((state) => state.categories.inflowLoaded);
  if (!loaded) return null;

  const over = inflowAmount < 0;
  const done = inflowAmount === 0;
  return (
    <Pressable style={[styles.readyChip, over && styles.readyChipOver]} onPress={onPress} accessibilityRole="button">
      {over ? <TriangleAlert size={12} color={colors.danger} /> : done ? <CheckCircle2 size={12} color={colors.success} /> : null}
      <AppText variant="caption" weight="semibold" style={layout.textOnHero} numberOfLines={1}>
        {over
          ? `Assigned ${formatCurrency(Math.abs(inflowAmount))} too much`
          : done
            ? 'Every rupee has a job'
            : `${formatCurrency(inflowAmount)} ready to assign`}
      </AppText>
      <ChevronRight size={12} color={colors.onHeroMuted} />
    </Pressable>
  );
}

export function BalanceHero({ balance, onReady }: { balance: Balance; onReady: () => void }) {
  const { accounts, ids, total, history } = balance;
  const first = history[0];
  const change = first ? total - first.balance : 0;

  return (
    <View style={styles.hero}>
      <Hatch color={colors.onHero} gap={9} opacity={0.05} />
      <ReadyChip onPress={onReady} />
      <AppText variant="caption" style={[layout.textOnHeroMuted, styles.heroLabel]}>
        {ids.size === accounts.length
          ? `Balance across ${accounts.length === 1 ? 'your account' : `all ${accounts.length} accounts`}`
          : `Balance across ${ids.size} of ${accounts.length} accounts`}
      </AppText>
      <AppText
        variant="display"
        tabular
        style={[layout.textOnHero, layout.textCenter]}
        numberOfLines={1}
        adjustsFontSizeToFit
      >
        {formatSignedCurrency(total)}
      </AppText>
      {first && history.length > 1 ? (
        <View style={[layout.rowXs, styles.centerRow]}>
          {Math.round(change) === 0 ? (
            <AppText variant="caption" style={layout.textOnHeroMuted}>
              No change
            </AppText>
          ) : (
            <>
              {change > 0 ? <ArrowUp size={13} color={colors.heroPositive} /> : <ArrowDown size={13} color={colors.heroNegative} />}
              <AppText variant="caption" weight="semibold" tabular style={{ color: change > 0 ? colors.heroPositive : colors.heroNegative }}>
                {formatSignedCurrency(change, true)}
              </AppText>
            </>
          )}
          <AppText variant="caption" style={layout.textOnHeroMuted}>
            {' '}
            since {formatDayMonth(first.date)}
          </AppText>
        </View>
      ) : null}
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
  heroLabel: {
    marginTop: spacing.sm
  },
  centerRow: {
    justifyContent: 'center'
  },
  readyChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    maxWidth: '100%',
    borderRadius: radii.full,
    backgroundColor: colors.heroControl,
    paddingHorizontal: spacing.md,
    paddingVertical: 6
  },
  readyChipOver: {
    backgroundColor: 'rgba(239, 107, 107, 0.22)'
  }
});
