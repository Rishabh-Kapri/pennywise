import { changeDetails, summarize, money, type Change } from './historyDisplay';
import { formatRelativeDay, formatShortDate, getSelectedMonthInHumanFormat, todayKey } from '../../utils/date';
import { useMemo, useState } from 'react';
import { apiClient } from '../../utils/api';
import { useAppSelector } from '../../app/hooks';

const day = (date: Date) => formatShortDate(date.toISOString());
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

type Preview = { id: string; legs: Leg[] } | null;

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
  const planTitle = getSelectedMonthInHumanFormat(month);
  const planStatus = plan?.capturedAt
    ? (plan.manual ? 'Saved manually' : 'Saved automatically') + ' · ' + day(new Date(plan.capturedAt))
    : 'No original plan saved';

  const userId = useAppSelector((state) => state.auth.user?.id);
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const tags = useAppSelector((state) => state.tags.tags);
  const [people, setPeople] = useState<{ id: string; name: string }[]>([]);
  const [entries, setEntries] = useState<Entry[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [more, setMore] = useState(false);
  const [preview, setPreview] = useState<Preview>(null);

  async function load(older = false) {
    setBusy(true);
    setError('');
    setPreview(null);
    try {
      if (!older) {
        setShowPlan(false);
        setPlan(null);
        setPeople([]);
        await apiClient
          .get<{ people: { id: string; name: string }[] }>('household')
          .then((data) => setPeople(data.people))
          .catch(() => setPeople([]));
        await apiClient
          .get<Plan>(planUrl)
          .then(setPlan)
          .catch(() => setError('Could not load the original plan.'));
      }
      const page = await apiClient.get<Entry[]>(
        older ? 'audit?before=' + entries[entries.length - 1].id : 'audit',
      );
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
    } catch {
      setError('Cannot undo this action. Check for later changes or an earlier reversal.');
    } finally {
      setBusy(false);
    }
  }

  async function confirm() {
    if (!preview || busy) return;
    setBusy(true);
    const versions = Object.fromEntries(
      preview.legs.map((leg) => [leg.transactionId ?? leg.categoryId, leg.version]),
    );
    try {
      await apiClient.post('audit/' + preview.id + '/undo', { versions });
      refresh();
      await load();
    } catch {
      setPreview(null);
      setError('Could not confirm undo. Refresh history before trying again.');
      setBusy(false);
    }
  }

  const hasEntries = entries.length > 0;
  const names = useMemo(() => {
    const map = new Map<string, string>();
    if (hasEntries) {
      for (const row of [...people, ...accounts, ...payees, ...tags, ...groups.flatMap((group) => group.categories)]) {
        if (row.id) map.set(row.id, row.name);
      }
    }
    return map;
  }, [hasEntries, people, accounts, payees, tags, groups]);
  const today = todayKey();
  const items = useMemo(
    () => historyItems(entries, names, userId, preview, today),
    [entries, names, userId, preview, today],
  );
  return {
    plan,
    planStatus,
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

function historyItems(entries: Entry[], names: Map<string, string>, userId: string | undefined, preview: Preview, today: string) {
  return entries.map((entry) => {
    const actor =
      entry.userId && entry.userId === userId
        ? 'You'
        : entry.actor === 'USER'
          ? 'Member ' + entry.userId?.slice(0, 6)
          : entry.actor === 'SYSTEM'
            ? 'System'
            : entry.actor;
    const date = new Date(entry.createdAt);
    const details = entry.changes.map((change) => changeDetails(change, names));
    const summary = summarize(entry.kind, details);
    const assignments = entry.changes.filter((c) => c.fields.budgeted);
    if (assignments.length === 1 && ['MOVE_MONEY', 'UNDO'].includes(entry.kind)) {
      const ch = assignments[0].fields.budgeted;
      if (ch?.type === 'increment') details.push({ label: 'Ready to Assign', fields: [money(-ch.delta)] });
    }
    if (entry.kind === 'MOVE_MONEY' && assignments.length && details.length === 2) {
      const first = assignments[0].fields.budgeted;
      if (first.type === 'increment') {
        const [from, to] = first.delta < 0 ? details : [details[1], details[0]];
        summary.title = money(Math.abs(first.delta)) + ' moved';
        summary.summary = from.label + ' → ' + to.label;
      }
    }
    const reversal =
      preview?.id === entry.id
        ? preview.legs.map((leg) => {
            if (!leg.transactionId) {
              return {
                label: leg.category + ' · ' + leg.month,
                fields: [money(leg.currentMinor / 100) + ' → ' + money((leg.currentMinor + leg.deltaMinor) / 100)],
              };
            }
            return changeDetails(
              {
                label: leg.label || 'Transaction',
                fields: Object.fromEntries(
                  Object.entries(leg.patch ?? {}).map(([key, to]) => [
                    key,
                    { type: 'set' as const, from: null, to },
                  ]),
                ),
              },
              names,
              true,
            );
          })
        : null;
    if (reversal && preview?.legs.length === 1 && !preview.legs[0].transactionId)
      reversal.push({ label: 'Ready to Assign', fields: [money(-preview.legs[0].deltaMinor / 100)] });
    return {
      ...summary,
      id: entry.id,
      kind: entry.kind,
      reversed: entry.reversed,
      canUndo: entry.canUndo && !entry.reversed,
      details,
      reversal,
      day: formatRelativeDay(todayKey(date), today),
      actor:
        actor +
        ' · ' +
        (entry.source === 'API' ? 'API' : entry.source.slice(0, 1) + entry.source.slice(1).toLowerCase()),
      time: date.toLocaleTimeString('en-IN', { hour: 'numeric', minute: '2-digit' }),
    };
  });
}
