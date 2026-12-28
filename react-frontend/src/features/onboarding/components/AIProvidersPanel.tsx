import { useState } from 'react';
import { AI_PROVIDERS } from '../aiProviders';
import { setAIModelPrivacy } from '../api';
import { useAISetup, type AISetup } from '../hooks/useAISetup';
import { useModelActions } from '../hooks/useModelActions';
import { MODEL_KINDS, servesKind } from '../modelKinds';
import type { AIModel, AIModelKind, AIProvider, AIProviderName } from '../types';
import { AddButton, AIGroup } from './AIGroup';
import { AIKeyForm } from './AIKeyForm';
import { AIKeyList } from './AIKeyList';
import { AIModelForm } from './AIModelForm';
import { AIModelRow } from './AIModelRow';
import { ModelPicker } from './ModelPicker';
import { ModelPrivacyForm } from './ModelPrivacyForm';
import list from './AIList.module.css';
import styles from './AIProvidersPanel.module.css';

const PROVIDER_NAMES = Object.keys(AI_PROVIDERS) as AIProviderName[];

/** The one form open at a time: a key's or a model's, saved or new. */
type Editor =
  | { type: 'key'; editing?: AIProvider }
  | { type: 'model'; kind: AIModelKind; editing?: AIModel; provider?: AIProviderName; typeName?: boolean };

interface AIProvidersPanelProps {
  /** Called with the keys and models whenever they load or change. */
  onChange?: (setup: AISetup) => void;
  /** The demo account can look but not change anything. */
  readOnly?: boolean;
}

/**
 * The user's own AI setup: keys (one per provider) and the models run with
 * them. One key can back several models, of either kind. Chat models are picked
 * from the provider's list; one added by name is tested before it's saved. Keys are write-only: the API only says one is saved.
 */
export function AIProvidersPanel({ onChange, readOnly }: AIProvidersPanelProps) {
  const { providers, models, loading, load } = useAISetup(onChange);
  const actions = useModelActions(load);
  const [editor, setEditor] = useState<Editor | null>(null);
  // Counts openings, so opening a form again starts it afresh.
  const [opened, setOpened] = useState(0);
  const [privacyFor, setPrivacyFor] = useState<string | null>(null);

  const unconfigured = PROVIDER_NAMES.filter((name) => !providers.some((p) => p.provider === name));
  const close = () => setEditor(null);
  const open = (next: Editor) => {
    setEditor(next);
    setOpened((count) => count + 1);
  };

  if (loading) return <p className={styles.muted}>Loading your AI setup…</p>;

  const keyEditor = editor?.type === 'key' ? editor : null;

  return (
    <div className={styles.panel}>
      <AIGroup
        title="Keys"
        description="One per provider. A key can back several models."
        count={providers.length}
        action={
          !readOnly &&
          unconfigured.length > 0 &&
          !(keyEditor && !keyEditor.editing) && <AddButton onClick={() => open({ type: 'key' })}>Add key</AddButton>
        }
      >
        {providers.length === 0 && !keyEditor && (
          <p className={list.empty}>{readOnly ? 'No keys are saved for this account.' : 'No keys yet. Add one to start.'}</p>
        )}
        {providers.length > 0 && (
          <AIKeyList
            providers={providers}
            models={models}
            readOnly={readOnly}
            onEdit={(provider) => open({ type: 'key', editing: provider })}
            onChanged={load}
          />
        )}
        {keyEditor && (
          <AIKeyForm
            key={opened}
            editing={keyEditor.editing}
            unconfigured={unconfigured}
            onSaved={async (provider) => {
              close();
              await load();
              // A new key does nothing without a model: offer the first one straight away.
              if (!keyEditor.editing) {
                open({ type: 'model', kind: AI_PROVIDERS[provider].decisionModel ? 'decision' : 'chat', provider });
              }
            }}
            onCancel={close}
          />
        )}
      </AIGroup>

      {MODEL_KINDS.map((info) => {
        const { kind, noun } = info;
        const ofKind = models.filter((m) => m.kind === kind);
        const modelEditor = editor?.type === 'model' && editor.kind === kind ? editor : null;
        const eligible = providers.filter((p) => servesKind(kind, p.provider));
        const listing = eligible.filter((p) => AI_PROVIDERS[p.provider].listsModels);
        const pickFrom =
          kind === 'chat' && modelEditor && !modelEditor.editing && !modelEditor.typeName
            ? listing.find((p) => p.provider === modelEditor.provider)?.provider
            : undefined;
        const needsKey = kind === 'embedding' ? 'Add an OpenRouter or Ollama key first' : 'Add a key first';
        return (
          <AIGroup
            key={kind}
            title={info.title}
            description={info.description}
            count={ofKind.length}
            action={
              !readOnly &&
              !(modelEditor && !modelEditor.editing) && (
                <AddButton
                  disabled={eligible.length === 0}
                  title={eligible.length > 0 ? undefined : needsKey}
                  onClick={() =>
                    open({ type: 'model', kind, provider: (eligible.find((p) => p.enabled) ?? eligible[0])?.provider })
                  }
                >
                  Add {noun}
                </AddButton>
              )
            }
          >
            {ofKind.length === 0 && !modelEditor && (
              <p className={list.empty}>{providers.length === 0 && !readOnly ? 'Add a key first.' : info.empty}</p>
            )}
            {ofKind.length > 0 && (
              <ul className={list.list}>
                {ofKind.map((model, index) => (
                  <AIModelRow
                    key={model.id}
                    list={ofKind}
                    index={index}
                    actions={actions}
                    readOnly={readOnly}
                    privacyOpen={privacyFor === model.id}
                    onTogglePrivacy={() => setPrivacyFor(privacyFor === model.id ? null : model.id)}
                    onEdit={() => open({ type: 'model', kind, editing: model })}
                  >
                    {privacyFor === model.id && (
                      <ModelPrivacyForm
                        model={model}
                        name={model.slug}
                        note="What you change here is for this model only; the rest follows its key."
                        save={(privacy) => setAIModelPrivacy(model.id, privacy)}
                        onClose={() => setPrivacyFor(null)}
                        onSaved={() => {
                          setPrivacyFor(null);
                          void load();
                        }}
                      />
                    )}
                  </AIModelRow>
                ))}
              </ul>
            )}
            {pickFrom && (
              <ModelPicker
                key={opened}
                providers={listing}
                provider={pickFrom}
                saved={ofKind}
                onTypeName={(provider) => open({ type: 'model', kind, provider, typeName: true })}
                onSaved={async () => {
                  close();
                  await load();
                }}
                onCancel={close}
              />
            )}
            {modelEditor && !pickFrom && (
              <AIModelForm
                key={opened}
                info={info}
                providers={providers}
                editing={modelEditor.editing}
                provider={modelEditor.provider}
                hasDefault={ofKind.length > 0}
                onSaved={async () => {
                  close();
                  await load();
                }}
                onCancel={close}
              />
            )}
          </AIGroup>
        );
      })}
    </div>
  );
}
