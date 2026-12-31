import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { Button, Options, Pill, Select } from '@/components/common';
import { Card } from '@/components/common/Card/Card';
import { refreshSelectedCategoryGroups } from '@/features/category/store/categorySlice';
import { apiClient } from '@/utils/api';
import { getCurrentMonthKey, getSelectedMonthInHumanFormat } from '@/utils/date.utils';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { GoalForm } from './GoalForm';
import { goalDetail, goalHeadline, goalRows, goalStatus, goalsShort, suggestionText, targetText, type Goal, type GoalOptions, type Goals } from './goals';
import { useResource } from './useResource';
import styles from './Plan.module.css';

const say = { money: formatCurrency, month: getSelectedMonthInHumanFormat };

/** Turns the suggested amount into a target, once a category is chosen for it. */
function SuggestedTarget({ g, h }: { g: Goal; h: ReturnType<typeof useResource<Goals>> }) {
  const dispatch = useAppDispatch();
  const { data: options } = useResource<GoalOptions>('planning/goals/options');
  const [chosen, setChosen] = useState<string>();
  const free = options?.categories.filter((c) => !c.goalId) ?? [];
  const category = chosen ?? (free.some((c) => c.id === g.cameFrom) ? g.cameFrom! : '');
  const approve = async () => {
    if (await h.run(() => apiClient.post(`planning/goals/${g.id}/category`, { categoryId: category, amount: g.suggested }))) dispatch(refreshSelectedCategoryGroups());
  };
  return (
    <div className={styles.suggestion}>
      <span>Set aside {formatCurrency(g.suggested!)} a month in</span>
      <Select aria-label={`Category for ${g.name}`} value={category} onChange={(e) => setChosen(e.target.value)}>
        <option value="">Choose a category</option>
        <Options items={free} />
      </Select>
      <Button size="sm" variant="primary" disabled={h.busy || !category} onClick={() => void approve()}>
        Set this target
      </Button>
      <p className={styles.muted}>{g.deadline ? 'What it takes to be there by your date.' : 'What your expected income leaves for it.'} It becomes the category’s monthly target.</p>
    </div>
  );
}

function GoalCard({ g, h }: { g: Goal; h: ReturnType<typeof useResource<Goals>> }) {
  const dispatch = useAppDispatch();
  const [mode, setMode] = useState<'edit' | 'remove'>();
  const rows = goalRows(g);
  const share = (v: number) => `${Math.min(100, (v / Math.max(g.target, 1)) * 100)}%`;
  const approve = async () => {
    const targets = Object.fromEntries(g.changes.map((c) => [c.categoryId, c.to.target]));
    if (await h.run(() => apiClient.post(`planning/goals/${g.id}/targets`, { targets }))) dispatch(refreshSelectedCategoryGroups());
  };
  if (mode === 'edit')
    return (
      <li>
        <Card title={`Edit ${g.name}`}>
          <EditOnly><GoalForm
            from={g}
            busy={h.busy}
            onSave={(input) => h.run(() => apiClient.put(`planning/goals/${g.id}`, input))}
            onCancel={() => setMode(undefined)}
          /></EditOnly>
        </Card>
      </li>
    );
  return (
    <li>
      <Card title={g.name} actions={<Pill tone={g.done || g.onTrack ? 'success' : g.deadline ? 'warning' : 'neutral'}>{goalStatus(g)}</Pill>}>
        {g.description && <p className={styles.muted}>{g.description}</p>}
        <p className={styles.headline}>{goalHeadline(g, say)}</p>
        {g.kind !== 'loan' && (
          <span
            className={styles.bar}
            role="img"
            aria-label={
              g.kind === 'spend'
                ? `${formatCurrency(g.spent)} spent and ${formatCurrency(g.saved)} saved of ${formatCurrency(g.target)}`
                : `${formatCurrency(g.saved)} of ${formatCurrency(g.target)}`
            }
          >
            <span className={styles.barFill} style={{ width: share(g.spent + g.saved) }} />
            {g.spent > 0 && <span className={styles.barFill} style={{ width: share(g.spent), background: 'var(--pl-second)' }} />}
          </span>
        )}
        {g.kind === 'spend' && g.spent > 0 && (
          <div className={styles.legend}>
            <span>
              <i style={{ background: 'var(--pl-second)' }} />
              Spent
            </span>
            <span>
              <i style={{ background: 'var(--pl-line)' }} />
              Still saved
            </span>
          </div>
        )}
        {rows.length > 0 && (
          <ul className={styles.list} aria-label={`${g.name} money`}>
            {rows.map((r, i) => (
              <li key={i} className={styles.row}>
                <span>{r.label}</span>
                <span className={styles.amount}>{formatSignedCurrency(r.value)}</span>
              </li>
            ))}
          </ul>
        )}
        <p className={styles.muted}>{goalDetail(g, say)}</p>
        {g.changes.length > 0 && !g.done && (
          <div className={styles.suggestion}>
            <ul>
              {g.changes.map((c) => (
                <li key={c.categoryId}>
                  {c.name}: {targetText(c.from, say)} → {suggestionText(c.to, getCurrentMonthKey(), say)}
                </li>
              ))}
            </ul>
            <EditOnly><Button size="sm" variant="primary" disabled={h.busy} onClick={() => void approve()}>
              {g.changes.length > 1 ? 'Set these targets' : 'Set this target'}
            </Button></EditOnly>
          </div>
        )}
        {!!g.suggested && !g.done && <EditOnly><SuggestedTarget g={g} h={h} /></EditOnly>}
        {mode === 'remove' ? (
          <div className={`${styles.actions} ${styles.foot}`}>
            <span>Remove this goal? Its accounts, categories, money and targets stay.</span>
            <EditOnly><Button size="sm" variant="danger" disabled={h.busy} onClick={() => void h.run(() => apiClient.delete(`planning/goals/${g.id}`))}>
              Remove
            </Button></EditOnly>
            <Button size="sm" variant="ghost" onClick={() => setMode(undefined)}>
              Keep
            </Button>
          </div>
        ) : (
          <div className={`${styles.actions} ${styles.foot}`}>
            <EditOnly><Button size="sm" variant="secondary" aria-label={`Edit ${g.name}`} onClick={() => setMode('edit')}>
              Edit
            </Button></EditOnly>
            <EditOnly><Button size="sm" variant="ghost" aria-label={`Remove ${g.name}`} onClick={() => setMode('remove')}>
              Remove
            </Button></EditOnly>
          </div>
        )}
      </Card>
    </li>
  );
}

/** Totals being built up, where the money is, and what would get them there. */
export function GoalsTab() {
  const h = useResource<Goals>('planning/goals');
  const [adding, setAdding] = useState(false);
  const data = h.data;
  return (
    <>
      <div className={styles.toolbar}>
        <p className={styles.muted}>
          {data ? goalsShort(data, formatCurrency) || 'A goal is a total you’re building up. Nothing in your budget changes until you approve it.' : 'Loading…'}
        </p>
        {!adding && (
          <EditOnly><Button variant="primary" onClick={() => setAdding(true)}>
            Add a goal
          </Button></EditOnly>
        )}
      </div>
      {h.error && (
        <p role="alert" className={styles.error}>
          {h.error}
        </p>
      )}
      {adding && (
        <Card title="New goal">
          <EditOnly><GoalForm busy={h.busy} onSave={(g) => h.run(() => apiClient.post('planning/goals', g))} onCancel={() => setAdding(false)} /></EditOnly>
        </Card>
      )}
      <ul className={styles.cards} aria-label="Goals">
        {data?.goals.map((g) => (
          <GoalCard key={g.id} g={g} h={h} />
        ))}
      </ul>
      {data && !data.goals.length && !adding && (
        <p className={styles.muted}>No goals yet. Add one with the amount you want to reach and the account it’s in.</p>
      )}
    </>
  );
}
