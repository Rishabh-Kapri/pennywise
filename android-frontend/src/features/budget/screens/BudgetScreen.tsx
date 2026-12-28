import { useCanEdit } from '../../sharing/useCanEdit';
import { layout } from '../../../components/layout';
import { refreshAfterUndo } from '../refreshAfterUndo';
import { BudgetHistory } from './BudgetHistory';
import { useState } from 'react';
import { Alert, Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { FolderPlus } from 'lucide-react-native';
import type { RootNavigation } from '../../../navigation/types';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { Button } from '../../../components/Button';
import { Screen } from '../../../components/Screen';
import { AppText, Caption } from '../../../components/AppText';
import { AmountSheet } from '../../../components/AmountKeypad';
import { GroupSheet } from '../../category/components/GroupSheet';
import { fetchAllCategoryGroups, fetchInflowAmount, updateCategoryBudget } from '../../category/store/categorySlice';
import type { CategoryGroup } from '../../category/types';
import { selectMonthInHumanFormat, selectSelectedMonth, setSelectedMonth } from '../store/budgetSlice';
import { formatCurrency, shiftMonth } from '../../../utils/date';
import { chartSeries, colors, radii, spacing } from '../../../theme';
import { GroupCard, type EditingCategory } from '../components/GroupCard';
import { MonthStepper } from '../components/MonthStepper';
import { ReadyToAssign } from '../components/ReadyToAssign';

function StatTile({ label, value, tone }: { label: string; value: number; tone?: 'danger' | 'success' }) {
  return (
    <View style={styles.statTile}>
      <Caption>{label}</Caption>
      <AppText weight="bold" tabular tone={tone} numberOfLines={1} adjustsFontSizeToFit>
        {formatCurrency(value)}
      </AppText>
    </View>
  );
}

export function BudgetScreen() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const navigation = useNavigation<RootNavigation>();
  const month = useAppSelector(selectSelectedMonth);
  const budgetId = useAppSelector(state => state.budgets.selectedBudget?.id);
  const monthLabel = useAppSelector(selectMonthInHumanFormat);
  const allGroups = useAppSelector((state) => state.categories.allCategoryGroups);
  const inflowAmount = useAppSelector((state) => state.categories.inflowAmount);
  const refreshing = useAppSelector((state) => state.categories.loading === 'pending');
  const [editing, setEditing] = useState<EditingCategory | null>(null);
  // a group's actions; 'new' adds a group
  const [groupSheet, setGroupSheet] = useState<CategoryGroup | 'new' | null>(null);

  // the system (inflow) group is Ready to Assign, shown in the hero instead
  const groups = allGroups.filter((group) => !group.isSystem);
  const assigned = groups.reduce((sum, group) => sum + (group.budgeted?.[month] ?? 0), 0);
  const spent = Math.max(-groups.reduce((sum, group) => sum + (group.activity?.[month] ?? 0), 0), 0);
  const available = groups.reduce((sum, group) => sum + (group.balance?.[month] ?? 0), 0);

  const moveMonth = (delta: number) => {
    const next = shiftMonth(month, delta);
    dispatch(setSelectedMonth(next));
    dispatch(fetchAllCategoryGroups(next));
  };

  // Assigned/available are derived from the category groups, and "ready to
  // assign" comes from the inflow amount, so both have to be refetched together
  // or the header totals disagree with the rows under them.
  const refresh = () => {
    if (month) dispatch(fetchAllCategoryGroups(month));
    dispatch(fetchInflowAmount());
  };

  return (
    <Screen
      style={layout.gapMd}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={refresh} tintColor={colors.primary} />}
    >
      <View style={styles.headerRow}>
        <AppText variant="title">Budget</AppText>
        <BudgetHistory key={budgetId} month={month} refresh={() => refreshAfterUndo(dispatch, month)} />
        <Button size="sm" variant="ghost" onPress={() => navigation.navigate('Plan')}>
          Plan
        </Button>
        <MonthStepper label={monthLabel} onMove={moveMonth} />
      </View>

      <ReadyToAssign amount={inflowAmount} monthLabel={monthLabel} />

      <View style={layout.columns}>
        <StatTile label="Assigned" value={assigned} />
        <StatTile label="Spent" value={spent} />
        <StatTile label="Available" value={available} tone={available < 0 ? 'danger' : undefined} />
      </View>

      {groups.map((group, index) => (
        <GroupCard
          key={group.id ?? group.name}
          group={group}
          month={month}
          color={chartSeries[index % chartSeries.length]}
          onActions={() => setGroupSheet(group)}
          onAssign={setEditing}
        />
      ))}

      {canEdit && <Pressable
        accessibilityRole="button"
        style={({ pressed }) => [styles.newGroup, pressed && styles.pressed]}
        onPress={() => setGroupSheet('new')}
      >
        <FolderPlus size={16} color={colors.primary} />
        <AppText weight="semibold" tone="primary">
          New group
        </AppText>
      </Pressable>}

      {canEdit && groupSheet ? (
        <GroupSheet group={groupSheet === 'new' ? null : groupSheet} month={month} onClose={() => setGroupSheet(null)} />
      ) : null}

      <AmountSheet
        visible={canEdit && editing !== null}
        title={editing ? `Assign to ${editing.name}` : ''}
        subtitle={editing ? `${formatCurrency(editing.balance)} available · type a sum like 1200+300` : undefined}
        initialValue={editing?.budgeted ?? 0}
        onClose={() => setEditing(null)}
        onSave={async (budgeted) => {
          if (editing && budgeted !== editing.budgeted) {
            const result = await dispatch(updateCategoryBudget({ categoryId: editing.id, month, budgeted }));
            if (updateCategoryBudget.rejected.match(result)) {
              Alert.alert('Could not save assignment', result.error.message ?? 'Try again.');
              return;
            }
          }
          setEditing(null);
        }}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  newGroup: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    paddingVertical: spacing.md,
    borderRadius: radii.md,
    borderWidth: 1,
    borderStyle: 'dashed',
    borderColor: colors.border
  },
  headerRow: {
    flexWrap: 'wrap',
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md
  },
  pressed: {
    opacity: 0.6
  },
  statTile: {
    flex: 1,
    alignItems: 'center',
    gap: 2,
    borderRadius: radii.md,
    backgroundColor: colors.surface,
    paddingVertical: 10,
    paddingHorizontal: spacing.sm
  }
});
