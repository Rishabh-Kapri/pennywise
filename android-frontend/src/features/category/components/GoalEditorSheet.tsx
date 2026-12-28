import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronLeft, ChevronRight, Minus, Plus } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ChoiceChips, ErrorNote, SwitchRow, TextField } from '../../../components/Form';
import { Sheet } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { shiftMonth } from '../../../utils/date';
import { evaluateAmount } from '../../../utils/expression';
import { draftFields, draftFrom, goalFrom, SCHEDULES, type GoalDraft } from '../goals/goalDraft';
import { GOAL_TYPE_HINTS, GOAL_TYPE_LABELS, monthYear, WEEKDAYS } from '../goals/goalText';
import type { CategoryGoal, GoalType } from '../types';
import { errorText } from '../../../utils/errors';

const TYPE_OPTIONS = (Object.keys(GOAL_TYPE_LABELS) as GoalType[]).map((value) => ({ value, label: GOAL_TYPE_LABELS[value] }));
const WEEKDAY_OPTIONS = WEEKDAYS.map((name, index) => ({
  value: String(index),
  label: name.slice(0, 3)
}));

export function GoalEditorSheet({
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
      setError(errorText(err, "Couldn't save the target"));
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
      <View style={layout.gapMd}>
        <AppText variant="label" tone="faint">
          Type
        </AppText>
        <ChoiceChips options={TYPE_OPTIONS} value={draft.type} onChange={(type) => update({ type })} />
        <Caption>{GOAL_TYPE_HINTS[draft.type]}</Caption>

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
    <View style={layout.gapSm}>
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
