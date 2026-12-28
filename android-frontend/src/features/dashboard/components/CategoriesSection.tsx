import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { AlertCircle, ArrowRight, ChevronRight } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { CircleButton, LetterTile, SectionHead } from '../../../components/Blocks';
import { ProgressBar } from '../../../components/ProgressBar';
import { chartSeries, colors, radii, screenPadding, spacing } from '../../../theme';
import { formatCompactCurrency, formatCurrency, formatMonthName } from '../../../utils/date';
import { selectSpendingSummary, type SpendingGroup } from '../store/dashboardSlice';

function CategoryGoal({ name, spent, budgeted, color, onPress }: { name: string; spent: number; budgeted: number; color: string; onPress: () => void }) {
  const hasBudget = budgeted > 0;
  const over = hasBudget && spent > budgeted;
  const percent = hasBudget ? (spent / budgeted) * 100 : 0;
  return (
    <Pressable
      style={({ pressed }) => [styles.goalCard, pressed && layout.pressed]}
      onPress={onPress}
      accessibilityRole="button"
    >
      <View style={layout.rowMd}>
        <LetterTile name={name} color={color} />
        <AppText weight="semibold" numberOfLines={1} style={layout.grow}>
          {name}
        </AppText>
        <CircleButton label={`Open ${name}`}>
          <ChevronRight size={16} color={colors.text} />
        </CircleButton>
      </View>
      <View style={styles.goalBox}>
        <View style={layout.rowMd}>
          <AppText weight="bold" tabular style={layout.grow}>
            {formatCurrency(spent)}
          </AppText>
          <AppText variant="caption" tone="faint" tabular>
            {hasBudget ? formatCurrency(budgeted) : 'Not budgeted'}
          </AppText>
        </View>
        <ProgressBar percent={percent} height={4} color={over ? colors.danger : color} />
        <View style={layout.rowMd}>
          <AppText variant="caption" tone={over ? 'danger' : 'muted'} numberOfLines={1} style={layout.grow}>
            {over
              ? `${formatCurrency(spent - budgeted)} over`
              : !hasBudget
                ? 'Nothing assigned'
                : spent === budgeted
                  ? 'Fully spent'
                  : `${formatCurrency(budgeted - spent)} left`}
          </AppText>
          {hasBudget ? (
            <AppText variant="caption" weight="bold" tabular>
              {`${Math.round(percent)}%`}
            </AppText>
          ) : null}
        </View>
      </View>
    </Pressable>
  );
}

const MAX_CATEGORIES = 5;

export function CategoriesSection({
  onBudget,
  onUncategorized,
  onCategory
}: {
  onBudget: () => void;
  onUncategorized: () => void;
  onCategory: (id: string) => void;
}) {
  const summary = useAppSelector(selectSpendingSummary);
  const activity = useAppSelector((state) => state.dashboard.activity);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  if (!summary) return null;
  const month = summary.month;
  const uncategorized = activity.filter(
    (txn) => txn.date.startsWith(month) && !txn.categoryId && !txn.transferAccountId
  ).length;
  const groups = summary.groups;
  const selectedIndex = Math.max(0, groups.findIndex((group) => group.id === selectedId));
  const selected: SpendingGroup | undefined = groups[selectedIndex];
  const color = chartSeries[selectedIndex % chartSeries.length];
  const categories = selected ? [...selected.categories].sort((a, b) => b.spent - a.spent).slice(0, MAX_CATEGORIES) : [];

  return (
    <View style={layout.gapSm}>
      <SectionHead title="Your categories" onViewAll={onBudget} />
      {!selected ? (
        <Card>
          <AppText variant="caption" tone="faint">
            No spending in {formatMonthName(month)} yet.
          </AppText>
        </Card>
      ) : (
        <>
          <ScrollView horizontal showsHorizontalScrollIndicator={false} style={styles.chipsBleed} contentContainerStyle={styles.chips}>
            {groups.map((group) => {
              const active = group.id === selected.id;
              return (
                <Pressable
                  key={group.id}
                  style={[styles.chip, active && styles.chipActive]}
                  onPress={() => setSelectedId(group.id)}
                  accessibilityRole="button"
                  accessibilityState={{ selected: active }}
                >
                  <AppText variant="caption" weight="semibold" style={active ? styles.chipActiveText : undefined} numberOfLines={1}>
                    {group.name}
                  </AppText>
                  <AppText variant="caption" tabular style={active ? styles.chipActiveSub : layout.textFaint}>
                    {formatCompactCurrency(group.spent)}
                  </AppText>
                </Pressable>
              );
            })}
          </ScrollView>
          {categories.map((category) => (
            <CategoryGoal
              key={category.id}
              name={category.name}
              spent={category.spent}
              budgeted={category.budgeted}
              color={color}
              onPress={() => onCategory(category.id)}
            />
          ))}
        </>
      )}
      {uncategorized > 0 ? (
        <Pressable style={layout.notice} onPress={onUncategorized}>
          <AlertCircle size={16} color={colors.warning} />
          <AppText variant="caption" weight="semibold" style={[layout.grow, layout.textWarning]}>
            {uncategorized} uncategorized {uncategorized === 1 ? 'transaction' : 'transactions'} in {formatMonthName(month)}
          </AppText>
          <ArrowRight size={14} color={colors.warning} />
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  chipsBleed: {
    marginHorizontal: -screenPadding
  },
  chips: {
    paddingHorizontal: screenPadding,
    gap: spacing.sm
  },
  chip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    borderRadius: radii.full,
    backgroundColor: colors.surface,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm
  },
  chipActive: {
    backgroundColor: colors.text
  },
  chipActiveText: {
    color: colors.background
  },
  chipActiveSub: {
    color: colors.background,
    opacity: 0.7
  },
  goalCard: {
    gap: spacing.sm,
    borderRadius: radii.lg,
    backgroundColor: colors.surface,
    padding: 10
  },
  goalBox: {
    gap: 6,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md,
    paddingVertical: 10
  }
});
