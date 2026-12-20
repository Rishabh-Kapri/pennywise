import { useEffect, useState } from 'react';
import { Button } from '@/components/common';
import { apiClient } from '@/utils';
import styles from './TransactionDetailPanel.module.css';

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
    <section className={styles.section} aria-label="Transfer confirmation">
      <span className={styles.sectionTitle}>Transfer confirmation</span>
      {error ? (
        <>
          <span role="alert" className={styles.errorText}>{error}</span>
          <Button size="sm" variant="secondary" onClick={() => setRevision((r) => r + 1)}>Refresh</Button>
        </>
      ) : !transfer ? (
        <span className={styles.emptyValue}>Checking both accounts…</span>
      ) : transfer.problem ? (
        <span role="alert" className={styles.errorText}>{transfer.problem}</span>
      ) : (
        <dl className={styles.facts}>
          {transfer.entries?.map((entry) => (
            <div className={styles.fact} key={entry.id}>
              <dt>{entry.account}</dt>
              <dd className={styles.factWrap}>
                {labels[entry.confirmation]}{entry.cutoff && ` · ${entry.cutoff}`}
                {entry.confirmation === 'PENDING' && transfer.canConfirm && (
                  <Button size="sm" variant="secondary" disabled={busy} aria-label={`Confirm posting on ${entry.account}`}
                    onClick={() => void confirm(entry)}>Confirm manually</Button>
                )}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </section>
  );
}
