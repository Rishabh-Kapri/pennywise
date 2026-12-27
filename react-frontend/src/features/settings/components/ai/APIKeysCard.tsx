import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { Copy, Key } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button, Input, Pill } from '@/components/common';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { apiClient, attempt, toast } from '@/utils';
import { formatDay } from './formatDay';
import { SettingsCard } from './SettingsCard';
import card from './SettingsCard.module.css';
import styles from './APIKeysCard.module.css';

interface APIKey {
  id: string;
  name: string;
  description?: string;
  keyId?: string;
  maskedKey?: string;
  scopes?: string[];
  rateLimit?: number;
  isActive?: boolean;
  expiresAt?: string;
  lastUsedAt?: string;
  createdAt?: string;
}

export function APIKeysCard() {
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const [keys, setKeys] = useState<APIKey[]>([]);
  const [loading, setLoading] = useState(true);
  const [newKeyName, setNewKeyName] = useState('');
  const [createdKey, setCreatedKey] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  const load = useCallback(
    () =>
      apiClient
        .get<APIKey[]>('keys')
        .then((res) => setKeys(res ?? []))
        .catch(() => setKeys([]))
        .finally(() => setLoading(false)),
    [],
  );

  useEffect(() => {
    load();
  }, [load]);

  const handleCreate = async (event: FormEvent) => {
    event.preventDefault();
    const name = newKeyName.trim();
    if (!name || creating) return;
    setCreating(true);
    setCreatedKey(null);
    await attempt('Could not create the key', async () => {
      // The API answers with the full key, once.
      const fullKey = await apiClient.post<string, { name: string }>('keys', { name });
      setCreatedKey(fullKey);
      setNewKeyName('');
      load();
    });
    setCreating(false);
  };

  const copyKey = async () => {
    if (!createdKey) return;
    try {
      await navigator.clipboard.writeText(createdKey);
      toast.success('Key copied');
    } catch {
      toast.error('Could not copy', { description: 'Select the key and copy it by hand.' });
    }
  };

  return (
    <SettingsCard
      icon={<Key size={18} weight="duotone" />}
      title="Pennywise API keys"
      description="For scripts and other apps that read or write this budget through the Pennywise API."
      aside={<Pill>{keys.length}</Pill>}
    >
      {createdKey && (
        <div className={styles.newKey} role="status">
          <div>
            <strong>Copy your new key now</strong>
            <span>It won't be shown again.</span>
          </div>
          <code className={styles.keyValue}>{createdKey}</code>
          <Button variant="secondary" size="sm" onClick={copyKey}>
            <Copy size={14} aria-hidden="true" /> Copy
          </Button>
        </div>
      )}

      {loading ? (
        <p className={card.text}>Loading keys…</p>
      ) : keys.length === 0 ? (
        <p className={card.text}>No API keys yet.</p>
      ) : (
        <ul className={styles.keyList}>
          {keys.map((key) => (
            <li key={key.id} className={styles.keyItem}>
              <div className={styles.keyMain}>
                <strong>{key.name}</strong>
                {key.maskedKey && <code>{key.maskedKey}</code>}
                {key.description && <span className={styles.muted}>{key.description}</span>}
              </div>
              <dl className={styles.keyMeta}>
                <div>
                  <dt>Scopes</dt>
                  <dd>{key.scopes?.join(', ') || 'read'}</dd>
                </div>
                <div>
                  <dt>Last used</dt>
                  <dd>{key.lastUsedAt ? formatDay(key.lastUsedAt) : 'Never'}</dd>
                </div>
                <div>
                  <dt>Expires</dt>
                  <dd>{key.expiresAt ? formatDay(key.expiresAt) : 'Never'}</dd>
                </div>
              </dl>
            </li>
          ))}
        </ul>
      )}

      {!isDemoUser && (
        <form onSubmit={handleCreate} className={styles.createKey}>
          <Input
            size="sm"
            className={styles.grow}
            type="text"
            placeholder="Name, e.g. Home Assistant"
            aria-label="New key name"
            value={newKeyName}
            maxLength={80}
            onChange={(event) => setNewKeyName(event.target.value)}
            disabled={creating}
          />
          <Button variant="primary" size="sm" type="submit" disabled={creating || !newKeyName.trim()}>
            {creating ? 'Creating…' : 'Create key'}
          </Button>
        </form>
      )}
    </SettingsCard>
  );
}
