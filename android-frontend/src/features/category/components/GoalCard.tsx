import { EditOnly } from '../../sharing/EditOnly';
import { useState } from 'react';
import { Alert, Pressable, StyleSheet, View } from 'react-native';
import { BellOff, Pencil, Plus, Target, Trash2 } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import { getGoalProgress } from '../goals/goalProgress';
import { describeGoal, describeRefill, GOAL_TYPE_LABELS } from '../goals/goalText';
import { deleteCategoryGoal, updateCategoryGoal } from '../store/categorySlice';
import type { Category } from '../types';
import { confirmDestructive } from '../../../utils/confirm';
import { errorText } from '../../../utils/errors';
import { GoalEditorSheet } from './GoalEditorSheet';
import { GoalProgressSummary } from './GoalProgressSummary';

/**
 * The category's target for the month (the web's GoalSection): what it asks
 * for, how much is funded, and Assign / Edit / Snooze / Remove.
 */
export function GoalCard({
  category,
  month,
  onAssign
}: {
  category: Category;
  month: string;
  /** set what's assigned this month */
  onAssign: (budgeted: number) => void;
}) {
  const dispatch = useAppDispatch();
  const [editing, setEditing] = useState(false);
  const goal = category.goal;
  const categoryId = category.id ?? '';
  const assigned = category.budgeted?.[month] ?? 0;

  const fail = (title: string) => (err: unknown) => Alert.alert(title, errorText(err));

  const editor = editing ? (
    <EditOnly><GoalEditorSheet
      initial={goal ?? null}
      month={month}
      onClose={() => setEditing(false)}
      onSave={async (next) => {
        await dispatch(updateCategoryGoal({ categoryId, goal: next })).unwrap();
        setEditing(false);
      }}
    /></EditOnly>
  ) : null;

  if (!goal) {
    return (
      <>
        <EditOnly><Pressable
          accessibilityRole="button"
          onPress={() => setEditing(true)}
          style={({ pressed }) => [styles.card, layout.rowMd, pressed && layout.pressed]}
        >
          <Target size={20} color={colors.primary} />
          <View style={layout.grow}>
            <AppText weight="semibold">Set a target</AppText>
            <Caption>How much this category needs and when, and what to assign each month.</Caption>
          </View>
          <Plus size={18} color={colors.primary} />
        </Pressable></EditOnly>
        {editor}
      </>
    );
  }

  const progress = getGoalProgress(category, month);
  const refill = describeRefill(goal);
  const snoozed = goal.snoozedMonth === month;

  const toggleSnooze = () =>
    dispatch(
      updateCategoryGoal({
        categoryId,
        goal: { ...goal, snoozedMonth: snoozed ? undefined : month }
      })
    )
      .unwrap()
      .catch(fail("Couldn't update the target"));

  const remove = () =>
    confirmDestructive(
      'Remove target',
      `Remove the target on ${category.name}?`,
      'Remove',
      () => void dispatch(deleteCategoryGoal(categoryId)).unwrap().catch(fail("Couldn't remove the target"))
    );

  return (
    <View style={styles.card}>
      <View style={layout.rowSm}>
        <AppText variant="label" tone="faint" style={layout.grow}>
          Target
        </AppText>
        <View style={styles.typeChip}>
          <AppText variant="caption" weight="semibold" tone="primary">
            {GOAL_TYPE_LABELS[goal.type]}
          </AppText>
        </View>
      </View>
      <AppText weight="semibold">{describeGoal(goal)}</AppText>
      {refill ? (
        <Caption>{refill}</Caption>
      ) : null}

      {progress ? (
        <GoalProgressSummary progress={progress} />
      ) : (
        <Caption>
          {month < goal.creationMonth ? 'This target starts in a later month.' : 'Nothing due this month.'}
        </Caption>
      )}

      {progress && progress.underfunded > 0 && !snoozed ? (
        <EditOnly><Button size="sm" onPress={() => onAssign(Math.round((assigned + progress.underfunded) * 100) / 100)}>
          {`Assign ${formatCurrency(progress.underfunded)}`}
        </Button></EditOnly>
      ) : null}

      <View style={styles.actions}>
        <EditOnly><Action icon={<Pencil size={14} color={colors.text} />} label="Edit" onPress={() => setEditing(true)} /></EditOnly>
        <EditOnly><Action
          icon={<BellOff size={14} color={colors.text} />}
          label={snoozed ? 'Unsnooze' : 'Snooze'}
          onPress={() => void toggleSnooze()}
        /></EditOnly>
        <EditOnly><Action icon={<Trash2 size={14} color={colors.danger} />} label="Remove" danger onPress={remove} /></EditOnly>
      </View>
      {editor}
    </View>
  );
}

function Action({ icon, label, onPress, danger }: { icon: React.ReactNode; label: string; onPress: () => void; danger?: boolean }) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [styles.action, pressed && layout.pressed]}
    >
      {icon}
      <AppText variant="caption" weight="semibold" tone={danger ? 'danger' : undefined}>
        {label}
      </AppText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.surface
  },
  typeChip: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: radii.full,
    backgroundColor: colors.primaryMuted
  },
  actions: { flexDirection: 'row', gap: spacing.sm, marginTop: 2 },
  action: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong
  }
});
