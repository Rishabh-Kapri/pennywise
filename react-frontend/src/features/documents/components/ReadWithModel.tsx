import { useEffect, useState } from 'react';
import { Button, Select } from '@/components/common';
import { fetchAIModels, fetchAIProviders } from '@/features/onboarding/api';
import { privacyRule } from '@/features/onboarding/modelPrivacy';
import { usableModels, type AIModel } from '@/features/onboarding/types';
import { errorMessage } from '@/utils';
import { NO_MODELS, overrideNote, pickAction, PICK_LABEL, PICK_NOTE, type ReadWith } from '../reading';
import styles from './ReadingDetails.module.css';

const keptFromReceipts = (model: AIModel) => privacyRule(model, model.privacy, 'receipts').mode === 'off';

/** Picks one of the owner's models for one receipt, past its privacy settings if they say so. */
export function ReadWithModel({ onRead, onClose }: { onRead: (pick: ReadWith) => void; onClose: () => void }) {
  const [models, setModels] = useState<AIModel[] | null>(null);
  const [modelId, setModelId] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    let current = true;
    Promise.all([fetchAIProviders(), fetchAIModels()])
      .then(([providers, all]) => current && setModels(usableModels(providers ?? [], all ?? [], 'chat')))
      .catch((err) => current && setError(errorMessage(err, "Couldn't load your models. Try again.")));
    return () => {
      current = false;
    };
  }, []);

  const model = models?.find((m) => m.id === modelId);
  const blocked = Boolean(model && keptFromReceipts(model));

  return (
    <form
      className={styles.picker}
      aria-label={PICK_LABEL}
      onSubmit={(event) => {
        event.preventDefault();
        if (model) onRead({ modelId: model.id, ...(blocked ? { ignorePrivacy: true } : {}) });
      }}>
      {error ? (
        <p role="alert">{error}</p>
      ) : models?.length === 0 ? (
        <p>{NO_MODELS}</p>
      ) : (
        <>
          <Select aria-label="Model" value={modelId} disabled={!models} onChange={(event) => setModelId(event.target.value)}>
            <option value="">{models ? 'Choose a model' : 'Loading your models…'}</option>
            {models?.map((m) => (
              <option key={m.id} value={m.id}>
                {m.slug}
                {keptFromReceipts(m) ? ' (kept from receipts)' : ''}
              </option>
            ))}
          </Select>
          <p>{PICK_NOTE}</p>
        </>
      )}
      {model && blocked && (
        <p className={styles.warning} role="alert">
          {overrideNote(model.slug)}
        </p>
      )}
      <div className={styles.pickerActions}>
        {models && models.length > 0 && (
          <Button type="submit" size="sm" disabled={!model}>
            {pickAction(blocked)}
          </Button>
        )}
        <Button type="button" variant="ghost" size="sm" onClick={onClose}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
