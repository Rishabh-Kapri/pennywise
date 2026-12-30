import { useEffect, useState } from 'react';
import { Button, Segmented } from '@/components/common';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import { apiClient, errorMessage } from '@/utils';
import { AUTOMATION_INTRO, AUTOMATION_TITLE, OWNER_ONLY, unreadText, type ReceiptAutomation } from '../reading';
import styles from './ReceiptAutomationCard.module.css';

const ON_OFF = [
  { value: 'off', label: 'Off' },
  { value: 'on', label: 'On' },
] as const;

/** Whether receipts are read when attached, and a way to read the ones that weren't. */
export function ReceiptAutomationCard({ pending, onQueued }: { pending: number; onQueued: () => void }) {
  const canEdit = useCanEdit();
  const [automation, setAutomation] = useState<ReceiptAutomation | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let current = true;
    apiClient
      .get<ReceiptAutomation>('documents/reading')
      .then((now) => current && setAutomation(now))
      .catch(() => undefined); // the documents below still work
    return () => {
      current = false;
    };
  }, [pending]);

  const save = async (change: () => Promise<ReceiptAutomation>, problem: string) => {
    setSaving(true);
    setError(null);
    try {
      setAutomation(await change());
      return true;
    } catch (err) {
      setError(errorMessage(err, problem));
      return false;
    } finally {
      setSaving(false);
    }
  };

  const readAll = async () => {
    if (await save(() => apiClient.post<ReceiptAutomation, object>('documents/reading', {}), "Couldn't start reading. Try again.")) onQueued();
  };

  if (!automation) return null;
  return (
    <section className={styles.card} aria-label={AUTOMATION_TITLE}>
      <div className={styles.row}>
        <h3 className={styles.title}>{AUTOMATION_TITLE}</h3>
        <Segmented
          label={AUTOMATION_TITLE}
          options={ON_OFF.map((option) => ({ ...option, disabled: saving || !automation.canEdit }))}
          value={automation.enabled ? 'on' : 'off'}
          onChange={(value) =>
            void save(() => apiClient.put<ReceiptAutomation, object>('documents/reading', { enabled: value === 'on' }), "Couldn't save this.")
          }
        />
      </div>
      <p className={styles.text}>{AUTOMATION_INTRO}</p>
      {!automation.canEdit && <p className={styles.text}>{OWNER_ONLY}</p>}
      {automation.unread > 0 && (
        <div className={styles.row}>
          <p className={styles.text}>{unreadText(automation.unread)}</p>
          {canEdit && (
            <Button variant="secondary" size="sm" onClick={() => void readAll()} disabled={saving}>
              Read {automation.unread === 1 ? 'it' : 'them all'}
            </Button>
          )}
        </div>
      )}
      {error && (
        <p className={styles.error} role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
