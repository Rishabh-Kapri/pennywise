import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronDown, ChevronRight } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { RowBar, Segmented } from '../../../components/charts';
import { colors, radii, spacing } from '../../../theme';
import { formatSignedCurrency } from '../../../utils/date';
import { defaultTreatment, formatPercent, shareOfIncome, type GroupSummary } from '../cashFlow';
import { setGroupTreatment } from '../store/reportSlice';
import type { GroupTreatment } from '../types';
import { Dot } from './reportParts';

const TREATMENTS: { value: GroupTreatment; label: string }[] = [
  { value: 'spending', label: 'Spending' },
  { value: 'oneOff', label: 'One-off' },
  { value: 'saving', label: 'Saving' }
];

/** A category group and how it counts, opening to its categories. */
export function SpendingGroupRow({
  group,
  color,
  max,
  income,
  monthCount,
  open,
  onToggle
}: {
  group: GroupSummary;
  color: string;
  max: number;
  income: number;
  monthCount: number;
  open: boolean;
  onToggle: () => void;
}) {
  const dispatch = useAppDispatch();

  const changeTreatment = (treatment: GroupTreatment) =>
    dispatch(
      setGroupTreatment({
        groupId: group.id,
        // picking the name-based guess drops the override
        treatment: treatment === defaultTreatment(group.id, group.name) ? null : treatment
      })
    );

  return (
    <View style={styles.groupBlock}>
      <Pressable style={styles.groupRow} onPress={onToggle}>
        {open ? <ChevronDown size={15} color={colors.faint} /> : <ChevronRight size={15} color={colors.faint} />}
        <Dot color={color} />
        <View style={layout.grow}>
          <View style={layout.rowSm}>
            <AppText weight="medium" numberOfLines={1} style={layout.grow}>
              {group.name}
            </AppText>
            <AppText weight="semibold" tabular>
              {formatSignedCurrency(group.total)}
            </AppText>
          </View>
          <RowBar value={group.total} max={max} color={color} />
          <AppText variant="caption" tone="faint">
            {formatPercent(shareOfIncome(group.total, income))} of income ·{' '}
            {formatSignedCurrency(group.total / monthCount)}/mo
            {group.treatment === 'oneOff' ? ' · one-off' : ''}
          </AppText>
        </View>
      </Pressable>
      {open ? (
        <View style={styles.groupBody}>
          <View style={styles.treatmentRow}>
            <Caption>Counts as</Caption>
            <Segmented options={TREATMENTS} value={group.treatment} onChange={changeTreatment} />
          </View>
          {group.categories.map((category) => (
            <View key={category.id} style={styles.categoryRow}>
              <AppText variant="caption" style={layout.grow} numberOfLines={1}>
                {category.name}
              </AppText>
              <AppText variant="caption" tone="faint" tabular>
                {formatSignedCurrency(category.total / monthCount)}/mo
              </AppText>
              <AppText variant="caption" weight="semibold" tabular style={styles.amountCol}>
                {formatSignedCurrency(category.total)}
              </AppText>
            </View>
          ))}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  groupBlock: {
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    overflow: 'hidden'
  },
  groupRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    padding: spacing.md
  },
  groupBody: {
    gap: spacing.sm,
    paddingHorizontal: spacing.md,
    paddingBottom: spacing.md
  },
  treatmentRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm
  },
  categoryRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingLeft: spacing.xl
  },
  amountCol: {
    minWidth: 72,
    textAlign: 'right'
  }
});
