import { useEffect, useState } from 'react';
import { apiClient } from '../../utils/api';
import { AppText } from '../../components/AppText';
import { SwitchRow } from '../../components/Form';
import { Card } from '../../components/Card';

export function DocumentSharing({ connectionId, sms }: { connectionId?: string; sms?: boolean }) {
  const [shared, setShared] = useState<boolean>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const path = 'document-sharing' + (sms ? '?kind=sms' : connectionId ? '?connectionId=' + connectionId : '');
  const title = sms ? 'Share original SMS' : connectionId ? 'Share original bank emails' : 'Share original statements and PDFs';
  const detail = sms ? 'Allow everyone in this budget to read past and future SMS you import from any device.' : connectionId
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

  const row = <SwitchRow title={title} detail={busy ? 'Saving…' : detail} value={!!shared}
    onChange={(value) => void save(value)} disabled={busy || shared === undefined} />;
  const content = <>{row}{error ? <AppText variant="caption">{error}</AppText> : null}</>;
  return connectionId ? content : <Card>{content}</Card>;
}
