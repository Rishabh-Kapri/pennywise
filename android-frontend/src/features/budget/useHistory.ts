import { formatCurrency, formatShortDate } from '../../utils/date';
import { useState } from 'react';
import { apiClient } from '../../utils/api';
import { useAppSelector } from '../../app/hooks';

const day = (date: Date) => formatShortDate(date.toISOString());
const money = (value: number) => {
  const minor = Math.round(value * 100);
  const fraction = Math.abs(minor) % 100;
  return (
    (minor < 0 ? '−' : '') +
    formatCurrency(Math.floor(Math.abs(minor) / 100)) +
    (fraction ? '.' + String(fraction).padStart(2, '0') : '')
  );
};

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
    if (Array.isArray(value)) return value.map((id) => names.get(id) ?? id).join(', ') || '—';
    if (field.endsWith('_id')) return names.get(String(value)) ?? String(value).slice(0, 8);
    return String(value);
  };
  const prefix = field === 'budgeted' ? '' : field.replace(/_ids?$/, '').replace(/_/g, ' ') + ' ';
  return prefix + display(change.from) + ' → ' + display(change.to);
}

export function useHistory(refresh: () => void) {
  const userId = useAppSelector((state) => state.auth.user?.id);
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const tags = useAppSelector((state) => state.tags.tags);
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
    } catch {
      setError('Cannot undo this action. Check for later changes or an earlier reversal.');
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
    } catch {
      setPreview(null);
      setError('Could not confirm undo. Refresh history before trying again.');
      setBusy(false);
    }
  }

  const names = new Map<string, string>();
  if (entries.length) {
    for (const row of [...accounts, ...payees, ...tags, ...groups.flatMap((group) => group.categories)]) {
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
    if (entry.changes.length === 1 && ['MOVE_MONEY', 'UNDO'].includes(entry.kind)) {
      const ch = entry.changes[0].fields.budgeted;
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
        actor + ' · ' + entry.source + ' · ' + day(date) + ' · ' + date.toLocaleTimeString('en-IN', { hour: '2-digit', minute: '2-digit' }),
    };
  });
  return { items, busy, error, more, load, review, confirm, cancel: () => setPreview(null) };
}
