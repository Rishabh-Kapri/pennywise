import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { View } from 'react-native';
import { useAppDispatch } from '../../app/hooks';
import { AppText, Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { Legend } from '../../components/charts';
import { PickerField, PickerModal } from '../../components/Picker';
import { ErrorNote, PillButton } from '../../components/Form';
import { chartColors, colors } from '../../theme';
import { confirmDestructive } from '../../utils/confirm';
import { apiClient } from '../../utils/api';
import { formatCurrency, formatSignedCurrency, getCurrentMonthKey, getSelectedMonthInHumanFormat } from '../../utils/date';
import { fetchAllCategoryGroups } from '../category/store/categorySlice';
import { GoalForm } from './GoalForm';
import { goalDetail, goalHeadline, goalRows, goalStatus, goalsShort, suggestionText, targetText, type Goal, type GoalOptions, type Goals } from './goals';
import { layout } from '../../components/layout';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

const say = { money: formatCurrency, month: getSelectedMonthInHumanFormat };

/** Turns the suggested amount into a target, once a category is chosen for it. */
function SuggestedTarget({ g, h }: { g: Goal; h: ReturnType<typeof useResource<Goals>> }) {
  const dispatch = useAppDispatch();
  const { data: options } = useResource<GoalOptions>('planning/goals/options');
  const [picking, setPicking] = useState(false);
  const [chosen, setChosen] = useState<string>();
  const free = options?.categories.filter((c) => !c.goalId) ?? [];
  const category = free.find((c) => c.id === (chosen ?? g.cameFrom));
  const approve = async () => {
    if (category && (await h.run(() => apiClient.post(`planning/goals/${g.id}/category`, { categoryId: category.id, amount: g.suggested }))))
      dispatch(fetchAllCategoryGroups(getCurrentMonthKey()));
  };
  return (
    <View style={styles.detail}>
      <PickerField label={`Set aside ${formatCurrency(g.suggested!)} a month in`} value={category?.name} placeholder="Choose a category" onPress={() => setPicking(true)} />
      <Caption>{g.deadline ? 'What it takes to be there by your date.' : 'What your expected income leaves for it.'} It becomes the category’s monthly target.</Caption>
      <Button size="sm" disabled={h.busy || !category} onPress={() => void approve()}>
        Set this target
      </Button>
      <PickerModal
        visible={picking}
        title="Set aside in"
        options={free.map((c) => ({ id: c.id, label: c.name, group: c.group }))}
        selectedId={category?.id}
        onSelect={(id) => {
          if (id) setChosen(id);
          setPicking(false);
        }}
        onClose={() => setPicking(false)}
      />
    </View>
  );
}

function GoalCard({ g, h }: { g: Goal; h: ReturnType<typeof useResource<Goals>> }) {
  const dispatch = useAppDispatch();
  const [editing, setEditing] = useState(false);
  const share = (v: number) => `${Math.min(100, (v / Math.max(g.target, 1)) * 100)}%` as const;
  const approve = async () => {
    const targets = Object.fromEntries(g.changes.map((c) => [c.categoryId, c.to.target]));
    if (await h.run(() => apiClient.post(`planning/goals/${g.id}/targets`, { targets }))) dispatch(fetchAllCategoryGroups(getCurrentMonthKey()));
  };
  const remove = () =>
    confirmDestructive(
      'Remove this goal?',
      'Its accounts, categories, money and targets stay.',
      'Remove',
      () => void h.run(() => apiClient.delete(`planning/goals/${g.id}`)),
      'Keep'
    );
  if (editing)
    return (
      <Card>
        <EditOnly><GoalForm from={g} busy={h.busy} onSave={(input) => h.run(() => apiClient.put(`planning/goals/${g.id}`, input))} onCancel={() => setEditing(false)} /></EditOnly>
      </Card>
    );
  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <AppText variant="heading" style={layout.grow}>
          {g.name}
        </AppText>
        <AppText variant="caption" tone={g.done || g.onTrack ? 'success' : g.deadline ? 'danger' : 'faint'}>
          {goalStatus(g)}
        </AppText>
      </View>
      {g.description ? <Caption>{g.description}</Caption> : null}
      <AppText>{goalHeadline(g, say)}</AppText>
      {g.kind === 'loan' ? null : (
        <View style={styles.bar}>
          <View style={[styles.barFill, { width: share(g.spent + g.saved) }]} />
          {g.spent > 0 ? <View style={[styles.barFill, { width: share(g.spent), backgroundColor: chartColors.spending }]} /> : null}
        </View>
      )}
      {g.kind === 'spend' && g.spent > 0 ? (
        <Legend
          items={[
            { label: 'Spent', color: chartColors.spending },
            { label: 'Still saved', color: colors.primary }
          ]}
        />
      ) : null}
      {goalRows(g).map((r, i) => (
        <View key={i} style={layout.rowSm}>
          <AppText style={layout.grow}>{r.label}</AppText>
          <AppText tabular>{formatSignedCurrency(r.value)}</AppText>
        </View>
      ))}
      <Caption>{goalDetail(g, say)}</Caption>
      {g.changes.length && !g.done ? (
        <View style={styles.detail}>
          {g.changes.map((c) => (
            <AppText key={c.categoryId} variant="caption">
              {c.name}: {targetText(c.from, say)} → {suggestionText(c.to, getCurrentMonthKey(), say)}
            </AppText>
          ))}
          <EditOnly><Button size="sm" disabled={h.busy} onPress={() => void approve()}>
            {g.changes.length > 1 ? 'Set these targets' : 'Set this target'}
          </Button></EditOnly>
        </View>
      ) : null}
      {g.suggested && !g.done ? <EditOnly><SuggestedTarget g={g} h={h} /></EditOnly> : null}
      <View style={layout.rowSm}>
        <EditOnly><PillButton label="Edit" onPress={() => setEditing(true)} /></EditOnly>
        <EditOnly><PillButton label="Remove" disabled={h.busy} onPress={remove} /></EditOnly>
      </View>
    </Card>
  );
}

/** Totals being built up, where the money is, and what would get them there. */
export function GoalsTab() {
  const h = useResource<Goals>('planning/goals');
  const [adding, setAdding] = useState(false);
  const data = h.data;
  return (
    <>
      <Caption>
        {data ? goalsShort(data, formatCurrency) || 'A goal is a total you’re building up. Nothing in your budget changes until you approve it.' : 'Loading…'}
      </Caption>
      {h.error ? <ErrorNote>{h.error}</ErrorNote> : null}
      {adding ? (
        <Card>
          <EditOnly><GoalForm busy={h.busy} onSave={(g) => h.run(() => apiClient.post('planning/goals', g))} onCancel={() => setAdding(false)} /></EditOnly>
        </Card>
      ) : (
        <EditOnly><Button size="sm" variant="secondary" onPress={() => setAdding(true)}>
          Add a goal
        </Button></EditOnly>
      )}
      {data?.goals.map((g) => (
        <GoalCard key={g.id} g={g} h={h} />
      ))}
      {data && !data.goals.length && !adding ? (
        <AppText muted>No goals yet. Add one with the amount you want to reach and the account it’s in.</AppText>
      ) : null}
    </>
  );
}
