import { useState } from 'react';
import { PencilSimple, Trash } from '@phosphor-icons/react';
import { attempt } from '@/utils';
import { AI_PROVIDERS } from '../aiProviders';
import { deleteAIProvider, saveAIProvider, setAIProviderPrivacy } from '../api';
import { describePrivacy } from '../modelPrivacy';
import type { AIModel, AIProvider } from '../types';
import { RowIconButton } from './AIGroup';
import { ModelPrivacyForm } from './ModelPrivacyForm';
import { ProviderMark } from './ProviderMark';
import styles from './AIList.module.css';

function keyText({ apiKeyHint, hasApiKey }: AIProvider) {
  if (apiKeyHint) return `••••${apiKeyHint}`;
  return hasApiKey ? 'Key saved' : 'No key';
}

/** Stands in for the key's models where what they can see is chosen. */
const anyModel = ({ provider, privacy }: AIProvider) =>
  ({ provider, privacy, slug: '', kind: AI_PROVIDERS[provider].decisionModel ? 'decision' : 'chat' }) as const;

interface AIKeyListProps {
  providers: AIProvider[];
  models: AIModel[];
  readOnly?: boolean;
  onEdit: (provider: AIProvider) => void;
  onChanged: () => Promise<void>;
}

export function AIKeyList({ providers, models, readOnly, onEdit, onChanged }: AIKeyListProps) {
  const [privacyFor, setPrivacyFor] = useState<string | null>(null);

  const toggle = (provider: AIProvider) =>
    attempt('Could not update the key', async () => {
      await saveAIProvider(provider.provider, { baseUrl: provider.baseUrl, enabled: !provider.enabled });
      await onChanged();
    });

  const remove = async (provider: AIProvider, count: number) => {
    const { label } = AI_PROVIDERS[provider.provider];
    const also = count > 0 ? ` and the ${count === 1 ? 'model' : `${count} models`} that use it` : '';
    if (!window.confirm(`Remove your ${label} key${also}?`)) return;
    await attempt('Could not remove the key', async () => {
      await deleteAIProvider(provider.provider);
      await onChanged();
    });
  };

  return (
    <ul className={styles.list}>
      {providers.map((provider) => {
        const count = models.filter((m) => m.providerId === provider.id).length;
        const { label } = AI_PROVIDERS[provider.provider];
        const privacy = describePrivacy(anyModel(provider));
        const isPrivacyOpen = privacyFor === provider.id;
        return (
          <li key={provider.id} className={`${styles.row} ${provider.enabled ? '' : styles.rowOff}`}>
            <ProviderMark provider={provider.provider} />
            <div className={styles.rowText}>
              <span className={styles.rowTitle}>
                {label}
                {!provider.enabled && <span className={`${styles.pill} ${styles.pillNeutral}`}>Disabled</span>}
              </span>
              <span className={styles.rowMeta}>
                {keyText(provider)}
                {provider.baseUrl ? ` · ${provider.baseUrl}` : ''}
                {` · ${count === 0 ? 'no models' : count === 1 ? '1 model' : `${count} models`}`}
              </span>
              {privacy && <span className={styles.rowMeta}>{privacy}</span>}
            </div>
            {!readOnly && (
              <div className={styles.actions}>
                <button
                  type="button"
                  className={styles.textButton}
                  aria-label={`Privacy for the ${label} key`}
                  aria-expanded={isPrivacyOpen}
                  onClick={() => setPrivacyFor(isPrivacyOpen ? null : provider.id)}
                >
                  Privacy
                </button>
                <button type="button" className={styles.textButton} onClick={() => toggle(provider)}>
                  {provider.enabled ? 'Disable' : 'Enable'}
                </button>
                <RowIconButton
                  label={`Edit the ${label} key`}
                  title="Edit"
                  icon={<PencilSimple size={16} />}
                  onClick={() => onEdit(provider)}
                />
                <RowIconButton
                  danger
                  label={`Remove the ${label} key`}
                  title="Remove"
                  icon={<Trash size={16} />}
                  onClick={() => remove(provider, count)}
                />
              </div>
            )}
            {isPrivacyOpen && (
              <ModelPrivacyForm
                model={anyModel(provider)}
                name={`every ${label} model`}
                note="Applies to all models on this key, unless a model has its own setting."
                save={(rules) => setAIProviderPrivacy(provider.provider, rules)}
                onClose={() => setPrivacyFor(null)}
                onSaved={() => {
                  setPrivacyFor(null);
                  void onChanged();
                }}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
}
