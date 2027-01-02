import { Checkbox } from '@/components/common';
import { useState, type FormEvent, type ReactNode } from 'react';
import { CircleNotch, Warning, WarningCircle } from '@phosphor-icons/react';
import { SearchSelect } from '@/components/common/pickers/SearchSelect';
import { attempt, errorMessage, toast } from '@/utils';
import { AI_PROVIDERS } from '../aiProviders';
import { createAIModel, setAIModelLimits, setAIModelPricing, updateAIModel } from '../api';
import { defaultEndpoint, defaultSlug, EMBEDDING_SWITCH_WARNING, servesKind, type ModelKindInfo } from '../modelKinds';
import { DEFAULT_CONTEXT, limitFields, limitsProblem, sameLimits, toLimits } from '../listedModels';
import {
  EMPTY_PRICES,
  priceFields,
  pricesValid,
  samePricing,
  toPricing,
  type PriceFields,
} from '../modelPricing';
import type { AIModel, AIProvider, AIProviderName } from '../types';
import { ProviderMark } from './ProviderMark';
import panel from './AIProvidersPanel.module.css';
import styles from './AIForm.module.css';

const PRICE_INPUTS: { field: keyof PriceFields; label: string; hint?: string }[] = [
  {
    field: 'perCall',
    label: 'Cost per call (USD)',
    hint: "For providers that charge per request, like TypeSafe. Failed calls aren't charged.",
  },
  { field: 'inputPerMillion', label: 'Input cost (USD / 1M tokens)' },
  { field: 'outputPerMillion', label: 'Output cost (USD / 1M tokens)' },
];

function Callout({ tone, icon, children }: { tone: 'Warn' | 'Bad'; icon: ReactNode; children: ReactNode }) {
  return (
    <p className={`${styles.callout} ${styles[`callout${tone}`]}`}>
      {icon}
      <span>{children}</span>
    </p>
  );
}

interface AIModelFormProps {
  info: ModelKindInfo;
  providers: AIProvider[];
  /** The model being edited; without it, the form adds one. Its key and kind can't change. */
  editing?: AIModel;
  /** The key a new model starts on. */
  provider?: AIProviderName;
  /** There's a model of this kind already, so ask whether the new one replaces it as the default. */
  hasDefault: boolean;
  onSaved: () => Promise<void>;
  onCancel: () => void;
}

/** Adds or edits a model. It's tested with a real call before it's saved. */
export function AIModelForm({ info, providers, editing, provider: first, hasDefault, onSaved, onCancel }: AIModelFormProps) {
  const { kind, noun } = info;
  const [provider, setProvider] = useState(editing?.provider ?? first);
  const [slug, setSlug] = useState(editing?.slug ?? (first ? defaultSlug(kind, first) : ''));
  const [endpoint, setEndpoint] = useState(editing ? (editing.endpoint ?? '') : first ? defaultEndpoint(kind, first) : '');
  const [prices, setPrices] = useState<PriceFields>(editing ? priceFields(editing) : EMPTY_PRICES);
  const [limits, setLimits] = useState(limitFields(editing));
  const [makeDefault, setMakeDefault] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const keyItems = providers.map((p) => ({
    id: p.provider,
    name: `${AI_PROVIDERS[p.provider].label} key${p.enabled ? '' : ' (disabled)'}`,
    leading: <ProviderMark provider={p.provider} small />,
    trailing: p.apiKeyHint ? `••••${p.apiKeyHint}` : undefined,
  }));
  const keyName = keyItems.find((item) => item.id === provider)?.name ?? '';
  const providerLabel = provider && keyName ? AI_PROVIDERS[provider].label : 'This provider';

  /** Saves what changed; changing only the price needs no test call. */
  const save = async (provider: AIProviderName) => {
    const model = { slug: slug.trim(), endpoint: kind === 'decision' ? endpoint.trim() : undefined };
    const isTested = !editing || model.slug !== editing.slug || (model.endpoint ?? '') !== (editing.endpoint ?? '');
    let id = editing?.id;
    if (!editing) id = (await createAIModel({ provider, kind, ...model, makeDefault }))?.id;
    else if (isTested) await updateAIModel(editing.id, model);

    const pricing = toPricing(prices);
    const isRepriced = !samePricing(pricing, editing ?? {});
    if (id && isRepriced) await attempt("Couldn't save the price", () => setAIModelPricing(id, pricing));
    const nextLimits = toLimits(limits);
    if (id && !sameLimits(nextLimits, editing ?? {})) {
      await attempt("Couldn't save the token limits", () => setAIModelLimits(id, nextLimits));
    }

    const description = isTested
      ? 'It answered the test call.'
      : isRepriced
        ? 'Past calls without a provider cost were repriced.'
        : undefined;
    toast.success(editing ? 'Model updated' : 'Model added', { description });
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!provider) return;
    if (!pricesValid(prices)) {
      setError('Prices must be numbers of dollars, 0 or more.');
      return;
    }
    const problem = kind === 'chat' && limitsProblem(limits);
    if (problem) {
      setError(problem);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await save(provider);
      await onSaved();
    } catch (err) {
      // A failed test (422) is the common case: show it next to the fields.
      setError(errorMessage(err, 'Could not save the model.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <form className={styles.editor} onSubmit={submit}>
      <strong className={styles.editorTitle}>{editing ? `Edit ${noun}` : `Add a ${noun}`}</strong>

      <div className={styles.fieldGrid}>
        <div className={styles.field}>
          <span>Key</span>
          {editing ? (
            <>
              <input className={styles.input} value={keyName} disabled />
              <small>To use another key, add the model again.</small>
            </>
          ) : (
            <SearchSelect
              variant="form"
              value={keyName}
              items={keyItems.filter((item) => servesKind(kind, item.id))}
              placeholder="Choose a key"
              emptyText="No keys match"
              onSelect={(item) => {
                const picked = item.id as AIProviderName;
                setProvider(picked);
                setSlug(defaultSlug(kind, picked) || slug);
                setEndpoint(defaultEndpoint(kind, picked) || endpoint);
              }}
            />
          )}
        </div>

        <label className={styles.field}>
          <span>Model</span>
          <input
            className={`${styles.input} ${styles.mono}`}
            value={slug}
            placeholder={kind === 'decision' ? 'provider/model' : ''}
            onChange={(event) => setSlug(event.target.value)}
          />
          {kind === 'chat' && <small>A small, cheap model is plenty for reading bank emails.</small>}
        </label>

        {kind === 'decision' && (
          <label className={`${styles.field} ${styles.fieldWide}`}>
            <span>Endpoint</span>
            <input
              className={`${styles.input} ${styles.mono}`}
              value={endpoint}
              placeholder="https://…/decisions"
              onChange={(event) => setEndpoint(event.target.value)}
            />
            <small>The decisions API URL. https only; plain http works only for a server on your own network.</small>
          </label>
        )}
        {PRICE_INPUTS.map(({ field, label, hint }) => (
          <label key={field} className={styles.field}>
            <span>{label}</span>
            <input
              className={styles.input}
              type="number"
              min="0"
              step="any"
              inputMode="decimal"
              placeholder="Not set"
              value={prices[field]}
              onChange={(event) => setPrices({ ...prices, [field]: event.target.value })}
            />
            {hint && <small>{hint}</small>}
          </label>
        ))}
        <small className={styles.fieldWide}>
          Used only when the provider doesn't report a cost itself. Saving a price reprices this model's earlier calls
          too. Leave blank for no price.
        </small>
        {kind === 'chat' && (
          <label className={styles.field}>
            <span>Longest reply (tokens)</span>
            <input
              className={styles.input}
              inputMode="numeric"
              placeholder="No limit"
              value={limits.reply}
              onChange={(event) => setLimits({ ...limits, reply: event.target.value })}
            />
            <small>For the assistant. A model's thinking counts too, so a low limit can cut an answer short.</small>
          </label>
        )}
        {kind === 'chat' && provider === 'ollama' && (
          <label className={styles.field}>
            <span>Context size (tokens)</span>
            <input
              className={styles.input}
              inputMode="numeric"
              placeholder={String(DEFAULT_CONTEXT)}
              value={limits.context}
              onChange={(event) => setLimits({ ...limits, context: event.target.value })}
            />
            <small>How much the model reads and writes at once. More needs more memory on your server.</small>
          </label>
        )}
      </div>

      {kind === 'decision' && (
        <Callout tone="Warn" icon={<Warning size={16} weight="fill" aria-hidden="true" />}>
          {providerLabel} must serve decision models at this endpoint. Your {providerLabel} key is sent to this address,
          so only use one you trust.
        </Callout>
      )}
      {kind === 'embedding' && (
        <Callout tone="Warn" icon={<Warning size={16} weight="fill" aria-hidden="true" />}>
          The model must return 1024 dimensions. {EMBEDDING_SWITCH_WARNING}
        </Callout>
      )}

      {!editing && hasDefault && (
        <label className={styles.check}>
          <Checkbox checked={makeDefault} onChange={(event) => setMakeDefault(event.target.checked)} />
          Make this the default {noun}
        </label>
      )}

      {error && (
        <Callout tone="Bad" icon={<WarningCircle size={16} weight="fill" aria-hidden="true" />}>
          {error}
        </Callout>
      )}

      <div className={styles.editorActions}>
        <button
          type="submit"
          className={styles.primaryButton}
          disabled={saving || !provider || !slug.trim() || (kind === 'decision' && !endpoint.trim())}
        >
          {saving ? (
            <>
              <CircleNotch size={14} weight="bold" className={panel.spin} aria-hidden="true" />
              Testing…
            </>
          ) : (
            'Test and save'
          )}
        </button>
        <button type="button" className={styles.ghostButton} onClick={onCancel} disabled={saving}>
          Cancel
        </button>
        <span className={styles.editorNote}>We send one tiny test call before saving.</span>
      </div>
    </form>
  );
}
