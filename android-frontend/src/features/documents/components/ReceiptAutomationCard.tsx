import { useEffect, useState } from 'react';
import { View } from 'react-native';
import { Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ErrorNote, SwitchRow } from '../../../components/Form';
import { layout } from '../../../components/layout';
import { apiClient } from '../../../utils/api';
import { errorText } from '../../../utils/errors';
import { useCanEdit } from '../../sharing/useCanEdit';
import { AUTOMATION_INTRO, AUTOMATION_TITLE, OWNER_ONLY, unreadText, type ReceiptAutomation } from '../reading';

/** Whether receipts are read when attached, and a way to read the ones that weren't. */
export function ReceiptAutomationCard({ pending, onQueued }: { pending: number; onQueued: () => void }) {
  const canEdit = useCanEdit();
  const [automation, setAutomation] = useState<ReceiptAutomation | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let live = true;
    apiClient
      .get<ReceiptAutomation>('documents/reading')
      .then((now) => {
        if (live) setAutomation(now);
      })
      .catch(() => undefined); // the documents below still work
    return () => {
      live = false;
    };
  }, [pending]);

  const save = async (change: () => Promise<ReceiptAutomation>, problem: string) => {
    if (saving) return false;
    setSaving(true);
    setError('');
    try {
      setAutomation(await change());
      return true;
    } catch (err) {
      setError(errorText(err, problem));
      return false;
    } finally {
      setSaving(false);
    }
  };

  const readAll = async () => {
    if (await save(() => apiClient.post<ReceiptAutomation>('documents/reading', {}), "Couldn't start reading. Try again.")) onQueued();
  };

  if (!automation) return null;
  return (
    <Card style={layout.gapMd}>
      <SwitchRow
        title={AUTOMATION_TITLE}
        detail={AUTOMATION_INTRO}
        value={automation.enabled}
        disabled={saving || !automation.canEdit}
        onChange={(enabled) =>
          void save(() => apiClient.put<ReceiptAutomation>('documents/reading', { enabled }), "Couldn't save this.")
        }
      />
      {automation.canEdit ? null : <Caption>{OWNER_ONLY}</Caption>}
      {automation.unread > 0 ? (
        <View style={layout.rowMd}>
          <Caption style={layout.grow}>{unreadText(automation.unread)}</Caption>
          {canEdit ? (
            <Button variant="secondary" size="sm" disabled={saving} onPress={() => void readAll()}>
              {automation.unread === 1 ? 'Read it' : 'Read them all'}
            </Button>
          ) : null}
        </View>
      ) : null}
      {error ? <ErrorNote>{error}</ErrorNote> : null}
    </Card>
  );
}
