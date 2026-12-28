import { StyleSheet, View } from 'react-native';
import { ArrowDown, ArrowUp } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { LetterTile } from '../../../components/Blocks';
import { colors, radii, spacing } from '../../../theme';
import { formatMonthName, shiftMonth } from '../../../utils/date';
import type { Category } from '../types';

export function CategoryTitle({
  category,
  groupName,
  color,
  month,
  change
}: {
  category: Category;
  groupName: string;
  color: string;
  month: string;
  /** percent more or less spent than the month before; null when there is nothing to compare */
  change: number | null;
}) {
  return (
    <View style={styles.titleBlock}>
      <View style={styles.titleTop}>
        <LetterTile name={category.name} color={color} size={48} />
        {change !== null && Math.round(change) !== 0 ? (
          <View style={styles.changeBlock}>
            <View style={[styles.changeBadge, change > 0 ? layout.tintDanger : layout.tintSuccess]}>
              {change > 0 ? <ArrowUp size={12} color={colors.danger} /> : <ArrowDown size={12} color={colors.success} />}
              <AppText variant="caption" weight="semibold" tone={change > 0 ? 'danger' : 'success'}>
                {`${Math.abs(Math.round(change))}%`}
              </AppText>
            </View>
            <AppText variant="caption" tone="faint">
              vs {formatMonthName(shiftMonth(month, -1), 'short')}
            </AppText>
          </View>
        ) : null}
      </View>
      <AppText variant="title" numberOfLines={2}>
        {category.name}
      </AppText>
      <Caption>{`${groupName} · ${formatMonthName(month)}`}</Caption>
    </View>
  );
}

const styles = StyleSheet.create({
  titleBlock: {
    gap: 2
  },
  titleTop: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginBottom: spacing.sm
  },
  changeBlock: {
    alignItems: 'flex-end',
    gap: 2
  },
  changeBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 3,
    borderRadius: radii.full,
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 3
  }
});
