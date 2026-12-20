import { useEffect, useState } from 'react';
import { apiClient } from '../../../utils/api';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { Button } from '../../../components/Button';

const labels = {
  PENDING: 'Awaiting confirmation',
  EMAIL: 'Confirmed by email',
  SMS: 'Confirmed by SMS',
  STATEMENT_LINE: 'Matched statement line',
  MANUAL: 'Manually confirmed',
  RECONCILIATION: 'Confirmed by reconciliation',
};

interface Entry {
  id: string;
  version: number;
  account: string;
  confirmation: keyof typeof labels;
  cutoff?: string;
}

interface Transfer {
  entries: Entry[] | null;
  problem?: string;
  canConfirm: boolean;
}

export function TransferConfirmation({ id }: { id: string }) {
  const [transfer, setTransfer] = useState<Transfer>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    let active = true;
    setTransfer(undefined);
    setError('');
    apiClient.get<Transfer>(`audit/transfers/${id}`).then(
      (result) => { if (active) setTransfer(result); },
      () => { if (active) setError('Could not check this transfer.'); },
    );
    return () => { active = false; };
  }, [id, revision]);

  async function confirm(entry: Entry) {
    setBusy(true);
    try {
      await apiClient.post(`audit/transfers/${entry.id}`, { version: entry.version });
      setRevision((r) => r + 1);
    } catch {
      setError('Could not confirm this entry. Refresh to check for changes.');
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <AppText weight="bold">Transfer confirmation</AppText>
      {error ? (
        <>
          <AppText>{error}</AppText>
          <Button size="sm" onPress={() => setRevision((r) => r + 1)}>Refresh</Button>
        </>
      ) : !transfer ? (
        <AppText muted>Checking both accounts…</AppText>
      ) : transfer.problem ? (
        <AppText>{transfer.problem}</AppText>
      ) : transfer.entries?.map((entry) => (
        <Card key={entry.id}>
          <AppText weight="semibold">{entry.account}</AppText>
          <AppText>{labels[entry.confirmation]}{entry.cutoff && ' · ' + entry.cutoff}</AppText>
          {entry.confirmation === 'PENDING' && transfer.canConfirm && (
            <Button size="sm" disabled={busy} onPress={() => void confirm(entry)}>Confirm manually</Button>
          )}
        </Card>
      ))}
    </Card>
  );
}
