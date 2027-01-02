import { Checkbox } from '@/components/common';
import { useState } from 'react';
import { errorMessage, toast } from '@/utils';
import { PRIVACY_INTRO, privacyModeLabel, privacyModes, privacyRule, privacyTasks, type ModelPrivacy, type PrivacyMode } from '../modelPrivacy';
import type { AIModel } from '../types';
import styles from './AIForm.module.css';
import list from './AIList.module.css';

interface ModelPrivacyFormProps {
  /** The model, or a key's stand-in for all of its models. */
  model: Pick<AIModel, 'provider' | 'slug' | 'kind' | 'privacy'>;
  /** Whose settings these are: "What <name> can see". */
  name: string;
  /** How a key's and a model's settings go together. */
  note: string;
  save: (privacy: ModelPrivacy) => Promise<unknown>;
  onSaved: () => void;
  onClose: () => void;
}

/** What one model, or every model on a key, may be sent, task by task. */
export function ModelPrivacyForm({ model, name, note, save, onSaved, onClose }: ModelPrivacyFormProps) {
  const [privacy, setPrivacy] = useState<ModelPrivacy>(model.privacy ?? {});
  const [saving, setSaving] = useState(false);
  const assistant = privacyRule(model, privacy, 'assistant');

  const submit = async () => {
    setSaving(true);
    try {
      await save(privacy);
      onSaved();
    } catch (err) {
      toast.error('Could not save the privacy settings', { description: errorMessage(err, 'Try again.') });
      setSaving(false);
    }
  };

  return (
    <form
      className={`${styles.editor} ${list.privacy}`}
      aria-label={`What ${name} can see`}
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      <strong className={styles.editorTitle}>What {name} can see</strong>
      <p className={styles.privacyIntro}>{note} {PRIVACY_INTRO}</p>
      <div className={styles.fieldGrid}>
        {privacyTasks(model.kind).map(({ task, label, hint }) => (
          <label key={task} className={styles.field}>
            <span>{label}</span>
            <select
              className={styles.input}
              disabled={privacyModes(model, task).length === 1}
              value={privacyRule(model, privacy, task).mode}
              onChange={(event) =>
                setPrivacy({ ...privacy, [task]: { ...privacyRule(model, privacy, task), mode: event.target.value as PrivacyMode } })
              }
            >
              {privacyModes(model, task).map((mode) => (
                <option key={mode} value={mode}>
                  {privacyModeLabel(model, task, mode)}
                </option>
              ))}
            </select>
            <small>{hint}</small>
          </label>
        ))}
      </div>
      {model.kind === 'chat' && assistant.mode === 'exact' && (
        <label className={styles.check}>
          <Checkbox
            checked={!!assistant.notes}
            onChange={(event) => setPrivacy({ ...privacy, assistant: { ...assistant, notes: event.target.checked } })}
          />
          Let the assistant read transaction notes
        </label>
      )}
      <div className={styles.editorActions}>
        <button type="submit" className={styles.primaryButton} disabled={saving}>
          {saving ? 'Saving…' : 'Save'}
        </button>
        <button type="button" className={styles.ghostButton} onClick={onClose} disabled={saving}>
          Cancel
        </button>
      </div>
    </form>
  );
}
