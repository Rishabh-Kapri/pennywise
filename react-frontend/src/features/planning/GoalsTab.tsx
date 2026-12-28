import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { Button, Pill } from '@/components/common';
import { Card } from '@/components/common/Card/Card';
import { refreshSelectedCategoryGroups } from '@/features/category/store/categorySlice';
import { apiClient } from '@/utils/api';
import { getSelectedMonthInHumanFormat } from '@/utils/date.utils';
import { formatCurrency } from '@/utils/format';
import { GoalForm } from './GoalForm';
import { goalDetail, goalHeadline, goalStatus, goalsShort, targetText, type Goal, type Goals } from './goals';
import { useResource } from './useResource';
import styles from './Plan.module.css';

const say = { money: formatCurrency, month: getSelectedMonthInHumanFormat };

function GoalCard({ g, h }: { g: Goal; h: ReturnType<typeof useResource<Goals>> }) {
  const dispatch = useAppDispatch();
  const [mode, setMode] = useState<'edit' | 'remove'>();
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
      <Card title={g.name} actions={<Pill tone={g.done || g.onTrack ? 'success' : 'warning'}>{goalStatus(g)}</Pill>}>
        <p className={styles.headline}>{goalHeadline(g, say)}</p>
        {g.kind !== 'loan' && (
          <span
            className={styles.bar}
            role="img"
            aria-label={
              g.kind === 'spend'
                ? `${formatCurrency(g.spent)} spent and ${formatCurrency(g.saved)} available of ${formatCurrency(g.target)}`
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
              Still available
            </span>
          </div>
        )}
        <p className={styles.muted}>{goalDetail(g, say)}</p>
        {g.changes.length > 0 && !g.done && (
          <div className={styles.suggestion}>
            <ul>
              {g.changes.map((c) => (
                <li key={c.categoryId}>
                  {c.name}: {targetText(c.from, say)} → {targetText(c.to, say)}
                </li>
              ))}
            </ul>
            <EditOnly><Button size="sm" variant="primary" disabled={h.busy} onClick={() => void approve()}>
              {g.changes.length > 1 ? 'Set these targets' : 'Set this target'}
            </Button></EditOnly>
          </div>
        )}
        {mode === 'remove' ? (
          <div className={`${styles.actions} ${styles.foot}`}>
            <span>Remove this goal? Its categories, money and targets stay.</span>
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

/** Outcomes, how close they are, and the category targets that would get there. */
export function GoalsTab() {
  const h = useResource<Goals>('planning/goals');
  const [adding, setAdding] = useState(false);
  const data = h.data;
  return (
    <>
      <div className={styles.toolbar}>
        <p className={styles.muted}>
          {data ? goalsShort(data, formatCurrency) || 'A goal suggests category targets. Nothing changes until you approve them.' : 'Loading…'}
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
        <p className={styles.muted}>No goals yet. Start with how many months of expenses you’d like to have covered.</p>
      )}
    </>
  );
}
