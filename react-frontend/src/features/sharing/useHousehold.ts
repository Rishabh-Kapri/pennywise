import { toast } from '@/utils';
import { useEffect, useState } from 'react';
import { refreshReports } from '../reports/store/reportSlice';
import { apiClient } from '../../utils/api';
import { useAppDispatch } from '../../app/hooks';
import { refreshTransactionList, payerSaved } from '../transactions/store/transactionSlice';

interface Account {
  accountId: string;
  name: string;
  owners: string[];
  version: number;
  eligible: number;
}
export interface Person {
  id: string;
  name: string;
  owner: boolean;
  userId?: string;
  automatic?: boolean;
}

interface Household {
  people: Person[];
  accounts: Account[];
  canManage: boolean;
  canEdit: boolean;
  attribution?: {
    version: number;
    type: 'INDIVIDUAL' | 'JOINT' | 'UNKNOWN';
    personId: string | null;
    income: boolean;
    source: string;
  };
}

export function useHousehold(transactionId?: string, onPayerSaved?: (id: string, version: number) => void) {
  const dispatch = useAppDispatch();
  const url = transactionId ? 'household/transactions/' + transactionId : 'household';
  const [data, setData] = useState<Household>();
  const [edits, setEdits] = useState<Record<string, string[]>>({});
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  const refresh = () => setRevision((n) => n + 1);
  useEffect(() => {
    let active = true;
    apiClient.get<Household>(url).then((value) => {
      if (active) {
        setData(value);
        setError('');
      }
    }, () => { if (active) setError('Could not load household details.'); });
    return () => { active = false; };
  }, [url, revision]);

  const owner = data?.people.find((p) => p.owner);
  const selected = (a: Account) => edits[a.accountId] ?? (a.version === 0 && owner ? [owner.id] : a.owners);
  function toggle(a: Account, id: string) {
    const ids = selected(a);
    setEdits({ ...edits, [a.accountId]: ids.includes(id) ? ids.filter((v) => v !== id) : [...ids, id] });
  }
  const changes = (data?.accounts ?? []).filter((a) => a.version === 0 ||
    selected(a).length !== a.owners.length || selected(a).some((id) => !a.owners.includes(id)));
  const count = changes.reduce((sum, a) => sum + (selected(a).length === 1 ? a.eligible : 0), 0);
  async function save(path: string, body: unknown) {
    if (busy) return;
    setBusy(true);
    try {
      const result = await apiClient.post<{ version?: number }>(path, body);
      if (transactionId && result.version) {
        dispatch(payerSaved({ id: transactionId, version: result.version }));
        onPayerSaved?.(transactionId, result.version);
      }
      dispatch(refreshReports());
      if (path === 'household/owners') {
        setEdits({});
        if (count) void dispatch(refreshTransactionList());
      }
      if (path === 'household/people') setName('');
      setData(undefined);
      refresh();
    } catch {
      if (path === 'household/link') {
        const message = 'Check that the person is available and the current profile has no ownership or transaction history.';
        toast.error('Could not link member', { description: message });
        refresh();
      } else {
        setError('Could not save. Refresh to check for changes or a duplicate name.');
      }
    } finally {
      setBusy(false);
    }
  }
  const canLink = (profile: Person) =>
    profile.automatic && !busy && !data?.accounts.some((account) =>
      account.owners.includes(profile.id) || selected(account).includes(profile.id)
    );
  const link = (previous: Person, personId: string) =>
    save('household/link', { previousId: previous.id, userId: previous.userId, personId });
  const add = () => save('household/people', { name: name.trim() });
  const confirm = () => save('household/owners', {
    confirmBackfill: true,
    accounts: changes.map((a) => ({ accountId: a.accountId, version: a.version, owners: selected(a) })),
  });
  const payer = data?.attribution;
  const current = payer?.personId ?? payer?.type ?? 'UNKNOWN';
  const options = [
    ...data?.people.map((p) => ({ label: p.name, value: p.id })) ?? [],
    { label: 'Joint', value: 'JOINT' }, { label: 'Unknown', value: 'UNKNOWN' },
  ];
  function attribute(value: string) {
    const individual = value !== 'JOINT' && value !== 'UNKNOWN';
    return save(url, { version: payer?.version, type: individual ? 'INDIVIDUAL' : value, personId: individual ? value : null });
  }
  function retry() {
    setEdits({});
    setData(undefined);
    setError('');
    refresh();
  }
  return { data, canLink, link, refresh, name, setName, add, confirm, error, busy, retry, changes, count, selected, toggle, payer, current, options, attribute };
}
