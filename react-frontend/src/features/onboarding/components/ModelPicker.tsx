import { useEffect, useState } from 'react';
import { CircleNotch, MagnifyingGlass, WarningCircle } from '@phosphor-icons/react';
import { Chip } from '@/components/common';
import { errorMessage, toast } from '@/utils';
import { AI_PROVIDERS } from '../aiProviders';
import { addListedModels, fetchListedModels } from '../api';
import { describeListed, findListed, LISTED_AT_ONCE, MAX_PICKED, type ListedModel } from '../listedModels';
import type { AIModel, AIProvider, AIProviderName } from '../types';
import panel from './AIProvidersPanel.module.css';
import form from './AIForm.module.css';
import styles from './ModelPicker.module.css';

interface ModelPickerProps {
  /** The keys whose provider has a list. */
  providers: AIProvider[];
  provider: AIProviderName;
  /** The saved chat models: shown as added. */
  saved: AIModel[];
  onTypeName: (provider: AIProviderName) => void;
  onSaved: () => Promise<void>;
  onCancel: () => void;
}

/** Adds chat models by ticking them on the provider's own list. */
export function ModelPicker({ providers, provider: first, saved, onTypeName, onSaved, onCancel }: ModelPickerProps) {
  const [provider, setProvider] = useState(first);
  /** The list and whose it is, so an old answer is never shown for another key. */
  const [loaded, setLoaded] = useState<{ provider: AIProviderName; models: ListedModel[]; error?: string } | null>(null);
  const [query, setQuery] = useState('');
  const [all, setAll] = useState(false);
  const [picked, setPicked] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let live = true;
    fetchListedModels(provider)
      .then((models) => live && setLoaded({ provider, models: models ?? [] }))
      .catch((err) => live && setLoaded({ provider, models: [], error: errorMessage(err, 'Could not get the list.') }));
    return () => {
      live = false;
    };
  }, [provider]);

  const list = loaded?.provider === provider ? loaded : null;
  const found = findListed(list?.models ?? [], query, all);
  const added = new Set(saved.filter((m) => m.provider === provider).map((m) => m.slug));
  const { label } = AI_PROVIDERS[provider];

  const choose = (name: AIProviderName) => {
    setProvider(name);
    setPicked([]);
  };

  const add = async () => {
    setSaving(true);
    try {
      await addListedModels(provider, picked);
      toast.success(picked.length === 1 ? 'Model added' : `${picked.length} models added`);
      await onSaved();
    } catch (err) {
      toast.error('Could not add the models', { description: errorMessage(err, 'Try again.') });
      setSaving(false);
    }
  };

  return (
    <section className={form.editor} aria-label="Add chat models">
      <strong className={form.editorTitle}>Add chat models</strong>
      {providers.length > 1 && (
        <div className={form.segmented} role="radiogroup" aria-label="Key">
          {providers.map(({ provider: name }) => (
            <button
              key={name}
              type="button"
              role="radio"
              aria-checked={name === provider}
              className={name === provider ? form.segmentActive : ''}
              onClick={() => choose(name)}
            >
              {AI_PROVIDERS[name].label}
            </button>
          ))}
        </div>
      )}
      <div className={styles.tools}>
        <label className={styles.search}>
          <MagnifyingGlass size={16} aria-hidden="true" />
          <input
            className={form.input}
            type="search"
            placeholder="Search models"
            aria-label="Search models"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
        </label>
        <Chip active={!all} onClick={() => setAll(!all)}>
          Works with the assistant
        </Chip>
      </div>

      {!list && (
        <p className={styles.note}>
          <CircleNotch size={14} weight="bold" className={panel.spin} aria-hidden="true" /> Getting {label}'s models…
        </p>
      )}
      {list?.error && (
        <p className={`${form.callout} ${form.calloutBad}`}>
          <WarningCircle size={16} weight="fill" aria-hidden="true" />
          <span>{list.error} You can still type a model's name.</span>
        </p>
      )}
      {list && !list.error && (
        <>
          <ul className={styles.models} aria-label={`${label} models`}>
            {found.slice(0, LISTED_AT_ONCE).map((model) => {
              const isAdded = added.has(model.slug);
              const isPicked = picked.includes(model.slug);
              return (
                <li key={model.slug}>
                  <label className={isAdded ? styles.added : ''}>
                    <input
                      type="checkbox"
                      checked={isAdded || isPicked}
                      disabled={isAdded || (!isPicked && picked.length >= MAX_PICKED)}
                      onChange={() =>
                        setPicked(isPicked ? picked.filter((slug) => slug !== model.slug) : [...picked, model.slug])
                      }
                    />
                    <span className={styles.text}>
                      <span className={styles.slug}>{model.slug}</span>
                      <small>{describeListed(model)}</small>
                    </span>
                    {isAdded && <small>Added</small>}
                  </label>
                </li>
              );
            })}
          </ul>
          <p className={styles.note} role="status">
            {found.length === 0
              ? 'No models match.'
              : found.length > LISTED_AT_ONCE
                ? `Showing ${LISTED_AT_ONCE} of ${found.length}. Search to see the others.`
                : `${found.length} ${found.length === 1 ? 'model' : 'models'}`}
          </p>
        </>
      )}

      <div className={form.editorActions}>
        <button type="button" className={form.primaryButton} disabled={saving || picked.length === 0} onClick={() => void add()}>
          {saving ? 'Adding…' : picked.length > 1 ? `Add ${picked.length} models` : 'Add model'}
        </button>
        <button type="button" className={form.ghostButton} disabled={saving} onClick={() => onTypeName(provider)}>
          Type a name instead
        </button>
        <button type="button" className={form.ghostButton} disabled={saving} onClick={onCancel}>
          Cancel
        </button>
      </div>
    </section>
  );
}
