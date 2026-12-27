import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { View } from 'react-native';
import { useAppDispatch } from '../../app/hooks';
import { AppText, Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { Legend } from '../../components/charts';
import { ErrorNote, PillButton } from '../../components/Form';
import { chartColors, colors } from '../../theme';
import { confirmDestructive } from '../../utils/confirm';
import { apiClient } from '../../utils/api';
import { formatCurrency, getCurrentMonthKey, getSelectedMonthInHumanFormat } from '../../utils/date';
import { fetchAllCategoryGroups } from '../category/store/categorySlice';
import { GoalForm } from './GoalForm';
import { goalDetail, goalHeadline, goalStatus, goalsShort, targetText, type Goal, type Goals } from './goals';
import { layout } from '../../components/layout';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

const say = { money: formatCurrency, month: getSelectedMonthInHumanFormat };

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
      'Its categories, money and targets stay.',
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
        <AppText variant="caption" tone={g.done || g.onTrack ? 'success' : 'danger'}>
          {goalStatus(g)}
        </AppText>
      </View>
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
            { label: 'Still available', color: colors.primary }
          ]}
        />
      ) : null}
      <Caption>{goalDetail(g, say)}</Caption>
      {g.changes.length && !g.done ? (
        <View style={styles.detail}>
          {g.changes.map((c) => (
            <AppText key={c.categoryId} variant="caption">
              {c.name}: {targetText(c.from, say)} → {targetText(c.to, say)}
            </AppText>
          ))}
          <EditOnly><Button size="sm" disabled={h.busy} onPress={() => void approve()}>
            {g.changes.length > 1 ? 'Set these targets' : 'Set this target'}
          </Button></EditOnly>
        </View>
      ) : null}
      <View style={layout.rowSm}>
        <EditOnly><PillButton label="Edit" onPress={() => setEditing(true)} /></EditOnly>
        <EditOnly><PillButton label="Remove" disabled={h.busy} onPress={remove} /></EditOnly>
      </View>
    </Card>
  );
}

/** Outcomes, how close they are, and the category targets that would get there. */
export function GoalsTab() {
  const h = useResource<Goals>('planning/goals');
  const [adding, setAdding] = useState(false);
  const data = h.data;
  return (
    <>
      <Caption>
        {data ? goalsShort(data, formatCurrency) || 'A goal suggests category targets. Nothing changes until you approve them.' : 'Loading…'}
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
        <AppText muted>No goals yet. Start with how many months of expenses you’d like to have covered.</AppText>
      ) : null}
    </>
  );
}
