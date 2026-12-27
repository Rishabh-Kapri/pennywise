import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronRight } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { InitialAvatar } from '../../../components/InitialAvatar';
import { layout } from '../../../components/layout';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import { formatLastUsed } from '../payeeUtils';
import type { Payee, PayeeStats } from '../types';

export function PayeeRow({ payee, stats, onPress }: { payee: Payee; stats?: PayeeStats; onPress: () => void }) {
  const used = stats?.transactionCount ?? 0;
  const ruleCount = stats?.ruleCount ?? 0;
  const last = formatLastUsed(stats?.lastUsed);
  return (
    <Pressable
      android_ripple={{ color: colors.surfaceTertiary }}
      style={({ pressed }) => [styles.row, pressed && layout.tintStrong]}
      onPress={onPress}
    >
      <InitialAvatar name={payee.name} size={38} />
      <View style={layout.grow}>
        <AppText weight="medium" numberOfLines={1}>
          {payee.name}
        </AppText>
        <Caption numberOfLines={1}>
          {used ? `${used} txn${used === 1 ? '' : 's'}` : 'Unused'}
          {last ? ` · ${last}` : ''}
          {ruleCount ? ` · ${ruleCount} rule${ruleCount === 1 ? '' : 's'}` : ''}
        </Caption>
      </View>
      {stats?.totalOutflow ? (
        <AppText variant="caption" weight="semibold" tabular>
          {formatCurrency(stats.totalOutflow)}
        </AppText>
      ) : null}
      <ChevronRight size={16} color={colors.faint} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    backgroundColor: colors.surface,
    borderRadius: radii.md,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.md,
    overflow: 'hidden'
  }
});
