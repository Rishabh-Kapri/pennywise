import { useState, type FormEvent } from 'react';
import { useAttempt } from '@/hooks/useAttempt';
import { AI_PROVIDERS } from '../aiProviders';
import { saveAIProvider } from '../api';
import type { AIProvider, AIProviderName } from '../types';
import styles from './AIForm.module.css';

interface AIKeyFormProps {
  /** The saved key being edited; without it, the form adds one. */
  editing?: AIProvider;
  /** Providers without a key yet. */
  unconfigured: AIProviderName[];
  onSaved: (provider: AIProviderName) => Promise<void>;
  onCancel: () => void;
}

export function AIKeyForm({ editing, unconfigured, onSaved, onCancel }: AIKeyFormProps) {
  const [provider, setProvider] = useState(editing?.provider ?? unconfigured[0]);
  const [apiKey, setApiKey] = useState('');
  const [baseUrl, setBaseUrl] = useState(editing?.baseUrl ?? '');
  const [saving, attemptSave] = useAttempt();
  const info = AI_PROVIDERS[provider];
  const isComplete = info.selfHosted ? baseUrl.trim() : editing || apiKey.trim();

  const submit = (event: FormEvent) => {
    event.preventDefault();
    void attemptSave(`Could not save the ${info.label} key`, async () => {
      await saveAIProvider(provider, {
        // Left blank while editing = keep the saved key.
        apiKey: editing && !apiKey.trim() ? undefined : apiKey.trim(),
        baseUrl: info.selfHosted ? baseUrl.trim() : undefined,
        enabled: editing?.enabled ?? true,
      });
      await onSaved(provider);
    });
  };

  return (
    <form className={styles.editor} onSubmit={submit}>
      <strong className={styles.editorTitle}>{editing ? `Edit your ${info.label} key` : 'Add a key'}</strong>

      {!editing && (
        <div className={styles.field}>
          <span>Provider</span>
          <div className={styles.segmented} role="radiogroup" aria-label="Provider">
            {unconfigured.map((name) => (
              <button
                key={name}
                type="button"
                role="radio"
                aria-checked={provider === name}
                className={provider === name ? styles.segmentActive : undefined}
                onClick={() => {
                  setProvider(name);
                  setApiKey('');
                  setBaseUrl('');
                }}
              >
                {AI_PROVIDERS[name].label}
              </button>
            ))}
          </div>
        </div>
      )}

      <div className={styles.fieldGrid}>
        {info.selfHosted && (
          <label className={styles.field}>
            <span>Server URL</span>
            <input
              className={styles.input}
              value={baseUrl}
              placeholder={info.serverPlaceholder}
              onChange={(event) => setBaseUrl(event.target.value)}
            />
            <small>Must be reachable from the internet; private addresses are refused.</small>
          </label>
        )}
        <label className={styles.field}>
          <span>
            API key
            {info.keyUrl && (
              <a href={info.keyUrl} target="_blank" rel="noreferrer">
                Get one
              </a>
            )}
          </span>
          <input
            className={styles.input}
            type="password"
            autoComplete="off"
            value={apiKey}
            placeholder={editing ? 'Leave blank to keep the saved key' : info.keyPlaceholder}
            onChange={(event) => setApiKey(event.target.value)}
          />
          <small>Encrypted before it's stored, and never shown again.</small>
        </label>
      </div>

      <div className={styles.editorActions}>
        <button type="submit" className={styles.primaryButton} disabled={saving || !isComplete}>
          {saving ? 'Saving…' : 'Save key'}
        </button>
        <button type="button" className={styles.ghostButton} onClick={onCancel} disabled={saving}>
          Cancel
        </button>
      </div>
    </form>
  );
}
