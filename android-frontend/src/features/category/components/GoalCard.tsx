import { EditOnly } from '../../sharing/EditOnly';
import { useState } from 'react';
import { Alert, Pressable, StyleSheet, View } from 'react-native';
import { BellOff, ChevronLeft, ChevronRight, Minus, Pencil, Plus, Target, Trash2 } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ChoiceChips, ErrorNote, SwitchRow, TextField } from '../../../components/Form';
import { ProgressBar } from '../../../components/ProgressBar';
import { Sheet } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency, shiftMonth } from '../../../utils/date';
import { evaluateAmount } from '../../../utils/expression';
import { draftFields, draftFrom, goalFrom, SCHEDULES, type GoalDraft } from '../goals/goalDraft';
import { getGoalProgress } from '../goals/goalProgress';
import { describeGoal, describeProgress, describeRefill, GOAL_TYPE_HINTS, GOAL_TYPE_LABELS, monthYear, WEEKDAYS } from '../goals/goalText';
import { deleteCategoryGoal, updateCategoryGoal } from '../store/categorySlice';
import type { Category, CategoryGoal, GoalType } from '../types';

const STATUS_COLOR = {
  funded: colors.success,
  underfunded: colors.warning,
  overspent: colors.danger,
  snoozed: colors.faint
} as const;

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

  const fail = (title: string) => (err: unknown) => Alert.alert(title, err instanceof Error ? err.message : 'Please try again.');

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
          style={({ pressed }) => [styles.card, styles.empty, pressed && styles.pressed]}
        >
          <Target size={20} color={colors.primary} />
          <View style={styles.grow}>
            <AppText weight="semibold">Set a target</AppText>
            <AppText variant="caption" muted>
              How much this category needs and when, and what to assign each month.
            </AppText>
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
    Alert.alert('Remove target', `Remove the target on ${category.name}?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Remove',
        style: 'destructive',
        onPress: () => void dispatch(deleteCategoryGoal(categoryId)).unwrap().catch(fail("Couldn't remove the target"))
      }
    ]);

  return (
    <View style={styles.card}>
      <View style={styles.row}>
        <AppText variant="label" tone="faint" style={styles.grow}>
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
        <AppText variant="caption" muted>
          {refill}
        </AppText>
      ) : null}

      {progress ? (
        <View style={styles.progress}>
          <ProgressBar percent={progress.percent} height={6} color={STATUS_COLOR[progress.status]} />
          <View style={styles.row}>
            <AppText variant="caption" weight="semibold" style={styles.grow}>
              {describeProgress(progress)}
            </AppText>
            {progress.needed > 0 ? (
              <AppText variant="caption" muted tabular>
                {`${formatCurrency(Math.max(progress.funded, 0))} of ${formatCurrency(progress.needed)}`}
              </AppText>
            ) : null}
          </View>
          {progress.overall ? (
            <AppText variant="caption" muted>
              {`${formatCurrency(Math.max(progress.overall.funded, 0))} of ${formatCurrency(progress.overall.target)} saved overall`}
            </AppText>
          ) : null}
          {progress.dueMonth ? (
            <AppText variant="caption" muted>
              {`Due ${monthYear(progress.dueMonth)}${progress.monthsLeft && progress.monthsLeft > 1 ? ` · ${progress.monthsLeft} months left` : ''}`}
            </AppText>
          ) : null}
        </View>
      ) : (
        <AppText variant="caption" muted>
          {month < goal.creationMonth ? 'This target starts in a later month.' : 'Nothing due this month.'}
        </AppText>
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
    <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [styles.action, pressed && styles.pressed]}>
      {icon}
      <AppText variant="caption" weight="semibold" tone={danger ? 'danger' : undefined}>
        {label}
      </AppText>
    </Pressable>
  );
}

const TYPE_OPTIONS = (Object.keys(GOAL_TYPE_LABELS) as GoalType[]).map((value) => ({ value, label: GOAL_TYPE_LABELS[value] }));
const WEEKDAY_OPTIONS = WEEKDAYS.map((name, index) => ({
  value: String(index),
  label: name.slice(0, 3)
}));

function GoalEditorSheet({
  initial,
  month,
  onClose,
  onSave
}: {
  initial: CategoryGoal | null;
  month: string;
  onClose: () => void;
  onSave: (goal: CategoryGoal) => Promise<void>;
}) {
  const [draft, setDraft] = useState<GoalDraft>(() => draftFrom(initial, month));
  const [amount, setAmount] = useState(initial ? String(initial.target) : '');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const update = (patch: Partial<GoalDraft>) => setDraft((current) => ({ ...current, ...patch }));
  const fields = draftFields(draft);

  const save = async () => {
    const goal = goalFrom({ ...draft, target: evaluateAmount(amount) ?? NaN }, initial, month);
    if (typeof goal === 'string') {
      setError(goal);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await onSave(goal);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't save the target");
      setSaving(false);
    }
  };

  return (
    <Sheet
      visible
      size="tall"
      title={initial ? 'Edit target' : 'New target'}
      onClose={onClose}
      footer={
        <Button disabled={saving} onPress={() => void save()}>
          {saving ? 'Saving…' : 'Save target'}
        </Button>
      }
    >
      <View style={styles.form}>
        <AppText variant="label" tone="faint">
          Type
        </AppText>
        <ChoiceChips options={TYPE_OPTIONS} value={draft.type} onChange={(type) => update({ type })} />
        <AppText variant="caption" muted>
          {GOAL_TYPE_HINTS[draft.type]}
        </AppText>

        {fields.isNeed ? (
          <>
            <AppText variant="label" tone="faint">
              Schedule
            </AppText>
            <ChoiceChips options={SCHEDULES} value={draft.schedule} onChange={(schedule) => update({ schedule })} />
          </>
        ) : null}

        <TextField label={fields.amountLabel} value={amount} onChangeText={setAmount} keyboardType="decimal-pad" placeholder="0" />

        {fields.showWeekday ? (
          <>
            <AppText variant="label" tone="faint">
              Every
            </AppText>
            <ChoiceChips options={WEEKDAY_OPTIONS} value={String(draft.weekday)} onChange={(day) => update({ weekday: Number(day) })} />
          </>
        ) : null}

        {fields.showEvery ? (
          <TextField
            label="Repeat every (months)"
            value={draft.every}
            onChangeText={(every) => update({ every })}
            keyboardType="number-pad"
          />
        ) : null}

        {fields.showDay ? (
          <Stepper
            label="By day of month"
            value={draft.day ? String(draft.day) : 'Last day'}
            onPrev={() => update({ day: draft.day <= 0 ? 31 : draft.day - 1 })}
            onNext={() => update({ day: draft.day >= 31 ? 0 : draft.day + 1 })}
            minus
          />
        ) : null}

        {fields.needsMonth ? (
          <Stepper
            label={fields.monthLabel}
            value={monthYear(draft.targetMonth)}
            onPrev={() => update({ targetMonth: shiftMonth(draft.targetMonth, -1) })}
            onNext={() => update({ targetMonth: shiftMonth(draft.targetMonth, 1) })}
          />
        ) : null}

        {fields.showRefill ? (
          <SwitchRow
            title="Refill up to the target"
            detail={draft.needsWholeAmount ? 'Leftover money counts toward next month.' : 'Set aside the full amount again each month.'}
            value={draft.needsWholeAmount}
            onChange={(needsWholeAmount) => update({ needsWholeAmount })}
          />
        ) : null}

        {error ? <ErrorNote>{error}</ErrorNote> : null}
      </View>
    </Sheet>
  );
}

function Stepper({
  label,
  value,
  onPrev,
  onNext,
  minus
}: {
  label: string;
  value: string;
  onPrev: () => void;
  onNext: () => void;
  /** − / + instead of arrows */
  minus?: boolean;
}) {
  return (
    <View style={styles.stepperField}>
      <AppText variant="label" tone="faint">
        {label}
      </AppText>
      <View style={styles.stepper}>
        <Pressable accessibilityLabel={`Earlier ${label}`} hitSlop={6} onPress={onPrev} style={styles.stepButton}>
          {minus ? <Minus size={16} color={colors.text} /> : <ChevronLeft size={16} color={colors.text} />}
        </Pressable>
        <AppText weight="semibold" tabular style={styles.stepValue}>
          {value}
        </AppText>
        <Pressable accessibilityLabel={`Later ${label}`} hitSlop={6} onPress={onNext} style={styles.stepButton}>
          {minus ? <Plus size={16} color={colors.text} /> : <ChevronRight size={16} color={colors.text} />}
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.surface
  },
  empty: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  pressed: { opacity: 0.7 },
  grow: { flex: 1, minWidth: 0 },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  typeChip: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: radii.full,
    backgroundColor: colors.primaryMuted
  },
  progress: { gap: 6 },
  actions: { flexDirection: 'row', gap: spacing.sm, marginTop: 2 },
  action: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong
  },
  form: { gap: spacing.md },
  stepperField: { gap: spacing.sm },
  stepper: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    padding: 4,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong
  },
  stepButton: {
    width: 36,
    height: 36,
    borderRadius: 18,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surface
  },
  stepValue: { flex: 1, textAlign: 'center' }
});
