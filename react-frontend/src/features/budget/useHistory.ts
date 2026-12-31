import { formatBudgetAmount as money } from '../../utils/format';
import { formatDate } from '../../utils/date.utils';
import { useState } from 'react';
import { ApiError, apiClient } from '../../utils/api';
import { errorText } from '../../utils/errorText';
import { useAppSelector } from '../../app/hooks';
import { describeParts, type CategoryPart } from '../transactions/split';

const day = (date: Date) => formatDate(date, { day: 'numeric', month: 'short', year: 'numeric' }, 'en-IN');

type Delta = { type: 'increment'; delta: number; result: number } | { type: 'set'; from: unknown; to: unknown };
type Change = { label: string; fields: Record<string, Delta> };
type Entry = {
  id: string;
  kind: string;
  actor: string;
  source: string;
  userId: string | null;
  createdAt: string;
  canUndo: boolean;
  reversed: boolean;
  changes: Change[];
};
type Leg = {
  transactionId?: string;
  label?: string;
  patch?: Record<string, unknown>;
  category: string;
  categoryId: string;
  month: string;
  version: number;
  currentMinor: number;
  deltaMinor: number;
};

function describe(field: string, change: Delta, names: Map<string, string>) {
  if (change.type === 'increment') {
    return money(change.result - change.delta) + ' → ' + money(change.result);
  }
  const display = (value: unknown) => {
    if (value == null || value === '') return '—';
    if (typeof value === 'number' && !field.startsWith('location_')) return money(value);
    if (field === 'category_parts') return describeParts(value as CategoryPart[], (id) => names.get(id)) || '—';
    if (Array.isArray(value)) return value.map((id) => names.get(id) ?? id).join(', ') || '—';
    if (field.endsWith('_id')) return names.get(String(value)) ?? String(value).slice(0, 8);
    return String(value);
  };
  const prefix = field === 'budgeted' ? '' : field === 'category_parts' ? 'split ' : field.replace(/_ids?$/, '').replace(/_/g, ' ') + ' ';
  return prefix + display(change.from) + ' → ' + display(change.to);
}

type Plan = {
  revision: number;
  canWrite: boolean;
  manual: boolean;
  capturedAt: string | null;
  lines: { name: string; original: number; current: number; opening: number; activity: number }[];
};

export function useHistory(refresh: () => void, month: string) {
  const [plan, setPlan] = useState<Plan | null>(null);
  const [showPlan, setShowPlan] = useState(false);
  const planUrl = 'audit/plans/' + month;
  async function savePlan() {
    if (!plan || busy) return;
    setBusy(true);
    setError('');
    try {
      await apiClient.post(planUrl, { revision: plan.revision });
      await load();
    } catch {
      setError('Could not save the plan. Refresh and try again.');
    } finally {
      setBusy(false);
    }
  }
  const planLines =
    plan?.lines.map(
      (l) =>
        l.name +
        ' · Opening ' +
        money(l.opening) +
        ' · Assigned ' +
        money(l.original) +
        ' → ' +
        money(l.current) +
        ' · Activity ' +
        money(l.activity),
    ) ?? [];
  const planTitle = plan?.capturedAt
    ? 'Original plan · ' +
      month +
      ' · ' +
      (plan.manual ? 'Manual' : 'Automatic') +
      ' · ' +
      day(new Date(plan.capturedAt))
    : 'No original plan for ' + month;

  const userId = useAppSelector((state) => state.auth.user?.id);
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const tags = useAppSelector((state) => state.tags.allTags);
  const [people, setPeople] = useState<{ id: string; name: string }[]>([]);
  const [entries, setEntries] = useState<Entry[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [more, setMore] = useState(false);
  const [preview, setPreview] = useState<{ id: string; legs: Leg[] } | null>(null);

  async function load(older = false) {
    setBusy(true);
    setError('');
    setPreview(null);
    try {
      if (!older) {
        setPlan(null);
        setPeople([]);
        await apiClient.get<{ people: { id: string; name: string }[] }>('household')
          .then((data) => setPeople(data.people))
          .catch(() => setPeople([]));
        await apiClient
          .get<Plan>(planUrl)
          .then(setPlan)
          .catch(() => setError('Could not load the original plan.'));
      }
      const page = await apiClient.get<Entry[]>(older ? 'audit?before=' + entries[entries.length - 1].id : 'audit');
      setEntries(older ? [...entries, ...page] : page);
      setMore(page.length === 30);
    } catch {
      setError('Could not load budget history. Try refreshing.');
    } finally {
      setBusy(false);
    }
  }

  async function review(id: string) {
    setPreview(null);
    setBusy(true);
    setError('');
    try {
      const legs = await apiClient.get<Leg[]>('audit/' + id + '/preview');
      setPreview({ id, legs });
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 409
          ? errorText(err.message)
          : 'Cannot undo this action. Check for later changes or an earlier reversal.',
      );
    } finally {
      setBusy(false);
    }
  }

  async function confirm() {
    if (!preview || busy) return;
    setBusy(true);
    const versions = Object.fromEntries(preview.legs.map((leg) => [leg.transactionId ?? leg.categoryId, leg.version]));
    try {
      await apiClient.post('audit/' + preview.id + '/undo', { versions });
      refresh();
      await load();
    } catch (err) {
      setPreview(null);
      setError(
        err instanceof ApiError && err.status === 409
          ? errorText(err.message)
          : 'Could not confirm undo. Refresh history before trying again.',
      );
      setBusy(false);
    }
  }

  const names = new Map<string, string>();
  if (entries.length) {
    for (const row of [...people, ...accounts, ...payees, ...tags, ...groups.flatMap((group) => group.categories)]) {
      if (row.id) names.set(row.id, row.name);
    }
  }
  const items = entries.map((entry) => {
    const actor =
      entry.userId && entry.userId === userId
        ? 'You'
        : entry.actor === 'USER'
          ? 'Member ' + entry.userId?.slice(0, 6)
          : entry.actor === 'SYSTEM'
            ? 'System'
            : entry.actor;
    const date = new Date(entry.createdAt);
    const kind = entry.kind.toLowerCase().replace(/_/g, ' ');
    const title = entry.reversed
      ? kind + ' · Undone'
      : entry.kind === 'UNDO'
        ? 'Undo applied'
        : entry.kind === 'MOVE_MONEY'
          ? 'Money moved'
          : kind[0].toUpperCase() + kind.slice(1);
    const lines = entry.changes.map(
      (change) =>
        change.label +
        '   ' +
        Object.entries(change.fields)
          .filter(([, delta]) => delta.type !== 'set' || delta.from !== null || delta.to !== null)
          .map(([field, delta]) => describe(field, delta, names))
          .join(' · '),
    );
    const assignments = entry.changes.filter((c) => c.fields.budgeted);
    if (assignments.length === 1 && ['MOVE_MONEY', 'UNDO'].includes(entry.kind)) {
      const ch = assignments[0].fields.budgeted;
      if (ch?.type === 'increment') lines.push('Ready to Assign   ' + money(-ch.delta));
    }
    const reversal =
      preview?.id === entry.id
        ? preview.legs.map((leg) =>
            leg.transactionId
              ? leg.label +
                ' · ' +
                Object.entries(leg.patch ?? {})
                  .map(([field, value]) =>
                    field === 'deleted'
                      ? value
                        ? 'Remove transaction'
                        : 'Restore transaction'
                      : describe(field, { type: 'set', from: null, to: value }, names).replace('— → ', '→ '),
                  )
                  .join(' · ')
              : leg.category +
                ' · ' +
                leg.month +
                '   ' +
                money(leg.currentMinor / 100) +
                ' → ' +
                money((leg.currentMinor + leg.deltaMinor) / 100),
          )
        : null;
    if (reversal && preview?.legs.length === 1 && !preview.legs[0].transactionId)
      reversal.push('Ready to Assign   ' + money(-preview.legs[0].deltaMinor / 100));
    return {
      id: entry.id,
      title,
      canUndo: entry.canUndo,
      lines,
      reversal,
      detail:
        actor +
        ' · ' +
        entry.source +
        ' · ' +
        day(date) +
        ' · ' +
        date.toLocaleTimeString('en-IN', { hour: '2-digit', minute: '2-digit' }),
    };
  });
  return {
    plan,
    planLines,
    planTitle,
    showPlan,
    togglePlan: () => setShowPlan(!showPlan),
    savePlan,
    items,
    busy,
    error,
    more,
    load,
    review,
    confirm,
    cancel: () => setPreview(null),
  };
}
