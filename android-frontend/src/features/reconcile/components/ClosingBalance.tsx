import { useEffect, useState } from 'react';
import { apiClient } from '../../../utils/api';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { Button } from '../../../components/Button';
import { money } from '../statementIdentity';
import type { StatementSectionReconciliation } from '../types';

interface Checkpoint {
  version: number;
  cutoff: string;
  expected: number;
  actual: number;
  verified: boolean;
  latest: string;
  canVerify: boolean;
}

export function ClosingBalance({
  statementId,
  section,
}: {
  statementId: string;
  section: StatementSectionReconciliation;
}) {
  const url = 'audit/checkpoints/' + statementId + '/' + section.index;
  const [result, setResult] = useState<Checkpoint | null>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    let active = true;
    setError(false);
    setResult(undefined);
    apiClient
      .get<Checkpoint | null>(url)
      .then((value) => {
        if (active) setResult(value);
      })
      .catch(() => {
        if (active) setError(true);
      });
    return () => {
      active = false;
    };
  }, [url, section, retry]);

  async function verify() {
    if (!result?.canVerify || busy) return;
    setBusy(true);
    try {
      await apiClient.post(url, { version: result.version });
      setRetry((r) => r + 1);
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  }
  if (!error && result === undefined) return null;
  const diff = result ? Math.round((result.actual - result.expected) * 100) / 100 : 0;
  const title = error
    ? 'Could not verify balance'
    : !result
      ? 'Closing balance unverified'
      : result.verified
        ? 'Closing balance verified'
        : diff
          ? 'Closing balance differs'
          : 'Closing balance matches';
  const detail = error
    ? 'Refresh to check for changes.'
    : !result
      ? 'A linked account, INR closing balance and statement cutoff are required.'
      : result.cutoff +
        ' · Statement ' +
        money(result.expected) +
        ' · Ledger ' +
        money(result.actual) +
        (diff ? ' · Off by ' + money(Math.abs(diff)) + '. Check posting dates, missing entries and duplicates.' : '') +
        (result.latest ? ' · Last verified ' + result.latest : '');
  return (
    <Card>
      <AppText weight="bold">{title}</AppText>
      <AppText tabular>{detail}</AppText>
      {error ? (
        <Button size="sm" onPress={() => setRetry((r) => r + 1)}>
          Retry
        </Button>
      ) : (
        result?.canVerify && (
          <Button size="sm" disabled={busy} onPress={() => void verify()}>
            Verify balance
          </Button>
        )
      )}
    </Card>
  );
}
