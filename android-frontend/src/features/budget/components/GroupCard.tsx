import { useCanEdit } from '../../sharing/useCanEdit';
import { layout } from '../../../components/layout';
import { Pressable, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { ChevronDown, ChevronUp, Ellipsis } from 'lucide-react-native';
import type { RootNavigation } from '../../../navigation/types';
import { useAppDispatch } from '../../../app/hooks';
import { Card } from '../../../components/Card';
import { CircleButton, LetterTile } from '../../../components/Blocks';
import { ProgressBar } from '../../../components/ProgressBar';
import { AppText, Caption } from '../../../components/AppText';
import { getGoalProgress } from '../../category/goals/goalProgress';
import { describeProgress } from '../../category/goals/goalText';
import { isUserGroup, toggleGroupCollapse } from '../../category/store/categorySlice';
import type { Category, CategoryGroup } from '../../category/types';
import { formatCurrency } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';

/** The assigned amount; tapping opens the calculator sheet. */
function AssignedButton({ value, onPress }: { value: number; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`Assigned ${formatCurrency(value)}. Edit`}
      style={({ pressed }) => [styles.input, pressed && styles.pressed]}
      onPress={onPress}
    >
      <AppText variant="caption" tone="faint">
        Assigned
      </AppText>
      <AppText weight="semibold" tabular style={!value && layout.textFaint}>
        {value ? formatCurrency(value) : '₹0'}
      </AppText>
    </Pressable>
  );
}

export type EditingCategory = { id: string; name: string; budgeted: number; balance: number };

function AvailablePill({ amount }: { amount: number }) {
  const tone = amount < 0 ? layout.tintDanger : amount > 0 ? layout.tintSuccess : layout.tintStrong;
  const toneText = amount < 0 ? layout.textDanger : amount > 0 ? styles.pillPositiveText : layout.textMuted;

  return (
    <View style={[styles.pill, tone]}>
      <AppText variant="caption" weight="semibold" tabular style={toneText}>
        {formatCurrency(amount)}
      </AppText>
    </View>
  );
}

/** A group's totals for the month; opened, its categories. */
export function GroupCard({
  group,
  month,
  color,
  onActions,
  onAssign
}: {
  group: CategoryGroup;
  month: string;
  color: string;
  onActions: () => void;
  onAssign: (category: EditingCategory) => void;
}) {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const groupBudgeted = group.budgeted?.[month] ?? 0;
  const groupSpent = Math.max(-(group.activity?.[month] ?? 0), 0);

  return (
    <Card style={styles.groupCard}>
      <Pressable style={styles.groupHeader} onPress={() => group.id && dispatch(toggleGroupCollapse(group.id))} accessibilityRole="button">
        <View style={layout.grow}>
          <AppText variant="heading" numberOfLines={1}>
            {group.name}
          </AppText>
          <Caption tabular>
            {`${formatCurrency(groupSpent)} of ${formatCurrency(groupBudgeted)} · ${formatCurrency(group.balance?.[month] ?? 0)} left`}
          </Caption>
        </View>
        {canEdit && isUserGroup(group) ? (
          <CircleButton label={`${group.name} actions`} onPress={onActions}>
            <Ellipsis size={16} color={colors.text} />
          </CircleButton>
        ) : null}
        <CircleButton label={group.collapsed ? `Expand ${group.name}` : `Collapse ${group.name}`}>
          {group.collapsed ? <ChevronDown size={16} color={colors.text} /> : <ChevronUp size={16} color={colors.text} />}
        </CircleButton>
      </Pressable>

      {!group.collapsed &&
        group.categories.map((category) => (
          <CategoryRow
            key={category.id ?? category.name}
            category={category}
            month={month}
            color={color}
            onAssign={onAssign}
          />
        ))}
    </Card>
  );
}

function CategoryRow({
  category,
  month,
  color,
  onAssign
}: {
  category: Category;
  month: string;
  color: string;
  onAssign: (category: EditingCategory) => void;
}) {
  const canEdit = useCanEdit();
  const navigation = useNavigation<RootNavigation>();
  const budgeted = category.budgeted?.[month] ?? 0;
  const categorySpent = Math.max(-(category.activity?.[month] ?? 0), 0);
  const balance = category.balance?.[month] ?? 0;
  const percent = budgeted > 0 ? (categorySpent / budgeted) * 100 : categorySpent > 0 ? 100 : 0;
  const goal = getGoalProgress(category, month);
  const goalNote = goal && goal.status !== 'funded' ? ` · ${describeProgress(goal)}` : '';

  return (
    <View style={styles.categoryRow}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`Open ${category.name}`}
        style={({ pressed }) => [styles.categoryMain, pressed && styles.pressed]}
        disabled={!category.id}
        onPress={() => category.id && navigation.navigate('Category', { id: category.id })}
      >
        <LetterTile name={category.name} color={color} size={36} />
        <View style={styles.categoryText}>
          <View style={layout.rowSm}>
            <AppText weight="semibold" numberOfLines={1} style={layout.grow}>
              {category.name}
            </AppText>
            <AvailablePill amount={balance} />
          </View>
          <ProgressBar percent={percent} height={4} color={balance < 0 ? colors.danger : color} />
          <AppText variant="caption" tone="faint" tabular numberOfLines={1}>
            {`${formatCurrency(categorySpent)} spent${goalNote}`}
          </AppText>
        </View>
      </Pressable>
      {!canEdit ? <AppText tabular>{formatCurrency(budgeted)}</AppText> : category.id ? (
        <AssignedButton
          value={budgeted}
          onPress={() => onAssign({ id: category.id as string, name: category.name, budgeted, balance })}
        />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  pressed: {
    opacity: 0.6
  },
  groupCard: {
    gap: 0,
    paddingVertical: 10
  },
  groupHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingBottom: 6
  },
  categoryRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingVertical: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  },
  categoryMain: {
    flex: 1,
    minWidth: 0,
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  categoryText: {
    flex: 1,
    minWidth: 0,
    gap: 5
  },
  pill: {
    borderRadius: radii.full,
    paddingHorizontal: spacing.sm,
    paddingVertical: 2
  },
  pillPositiveText: {
    color: colors.success
  },
  input: {
    minWidth: 84,
    borderRadius: radii.sm,
    borderWidth: 1,
    borderColor: colors.border,
    alignItems: 'flex-end',
    justifyContent: 'center',
    paddingHorizontal: 10,
    paddingVertical: 5
  }
});
