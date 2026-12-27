import { StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import { formatLastUsed } from '../payeeUtils';
import type { PayeeStats } from '../types';

export function PayeeStatGrid({ stats, topCategory }: { stats?: PayeeStats; topCategory?: string }) {
  const cells = [
    ['Transactions', (stats?.transactionCount ?? 0).toLocaleString('en-IN')],
    ['Spent', formatCurrency(stats?.totalOutflow ?? 0)],
    ...((stats?.totalInflow ?? 0) > 0 ? [['Received', formatCurrency(stats?.totalInflow ?? 0)]] : []),
    ['Last used', formatLastUsed(stats?.lastUsed) ?? '—'],
    ['Usually', topCategory ?? '—']
  ];
  return (
    <View style={styles.grid}>
      {cells.map(([label, value]) => (
        <View key={label} style={styles.cell}>
          <AppText variant="label" tone="faint">
            {label}
          </AppText>
          <AppText weight="semibold" numberOfLines={1} tabular>
            {value}
          </AppText>
        </View>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  grid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    rowGap: spacing.md,
    backgroundColor: colors.surfaceStrong,
    borderRadius: radii.lg,
    padding: spacing.lg
  },
  cell: {
    width: '50%',
    gap: 2,
    paddingRight: spacing.sm
  }
});
