import { Switch } from '@/components/common';
import { useEffect, useState } from 'react';
import { apiClient } from '../../utils/api';
import styles from './components/Sharing.module.css';

export function DocumentSharing({ connectionId }: { connectionId?: string }) {
  const [shared, setShared] = useState<boolean>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const path = 'document-sharing' + (connectionId ? '?connectionId=' + connectionId : '');
  const title = connectionId ? 'Share original bank emails' : 'Share original statements and PDFs';
  const detail = connectionId
    ? 'Allow everyone in this budget to read past and future bank emails from this mailbox.'
    : 'Share your past and future reconciliation details, original statements and attached PDFs with this budget. Posted transactions stay visible either way.';

  useEffect(() => {
    let active = true;
    apiClient.get<{ shared: boolean }>(path).then(
      (value) => { if (active) setShared(value.shared); },
      () => { if (active) setError('Could not load sharing preferences. Reopen settings to retry.'); }
    );
    return () => { active = false; };
  }, [path]);

  async function save(value: boolean) {
    if (busy || shared === undefined) return;
    setBusy(true);
    setError('');
    try {
      const result = await apiClient.put<{ shared: boolean }>(path, { shared: value });
      setShared(result.shared);
    } catch {
      setError('Could not confirm this change. Reopen settings to check.');
    } finally {
      setBusy(false);
    }
  }

  return (
    <label className={styles.preference}>
      <span>
        <strong>{title}</strong>
        <span className={styles.muted} role="status">{error || (busy ? 'Saving…' : detail)}</span>
      </span>
      <Switch
        aria-label={title}
        checked={!!shared}
        disabled={busy || shared === undefined}
        onChange={(event) => void save(event.target.checked)}
      />
    </label>
  );
}
