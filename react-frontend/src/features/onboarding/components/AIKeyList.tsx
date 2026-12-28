import { PencilSimple, Trash } from '@phosphor-icons/react';
import { attempt } from '@/utils';
import { AI_PROVIDERS } from '../aiProviders';
import { deleteAIProvider, saveAIProvider } from '../api';
import type { AIModel, AIProvider } from '../types';
import { RowIconButton } from './AIGroup';
import { ProviderMark } from './ProviderMark';
import styles from './AIList.module.css';

function keyText({ apiKeyHint, hasApiKey }: AIProvider) {
  if (apiKeyHint) return `••••${apiKeyHint}`;
  return hasApiKey ? 'Key saved' : 'No key';
}

interface AIKeyListProps {
  providers: AIProvider[];
  models: AIModel[];
  readOnly?: boolean;
  onEdit: (provider: AIProvider) => void;
  onChanged: () => Promise<void>;
}

export function AIKeyList({ providers, models, readOnly, onEdit, onChanged }: AIKeyListProps) {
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
            </div>
            {!readOnly && (
              <div className={styles.actions}>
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
          </li>
        );
      })}
    </ul>
  );
}
