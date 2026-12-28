import { useState } from 'react';
import { View } from 'react-native';
import { Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { layout } from '../../../components/layout';
import {
  AI_PROVIDERS,
  MODEL_KINDS,
  PROVIDER_NAMES,
  llmApi,
  type AIModel,
  type AIModelKind,
  type AIProvider,
  type AIProviderName
} from '../llmSetup';
import { useAISetup } from '../useAISetup';
import { AIKeyList } from './AIKeyList';
import { AIKeySheet } from './AIKeySheet';
import { AIModelList } from './AIModelList';
import { AIModelSheet } from './AIModelSheet';
import { KeyActionsSheet } from './KeyActionsSheet';
import { ModelActionsSheet } from './ModelActionsSheet';
import { ModelPickerSheet } from './ModelPickerSheet';
import { ModelPrivacySheet } from './ModelPrivacySheet';

type OpenSheet =
  | { sheet: 'key'; existing?: AIProvider }
  | { sheet: 'keyActions' | 'keyPrivacy'; key: AIProvider }
  | { sheet: 'pick'; provider: AIProviderName }
  | { sheet: 'model'; kind: AIModelKind; saved?: AIModel; provider?: AIProviderName }
  | { sheet: 'actions' | 'privacy'; model: AIModel }
  | null;

/** The user's AI keys and the models run with them. */
export function AIModelsPanel() {
  const setup = useAISetup();
  const [open, setOpen] = useState<OpenSheet>(null);
  const close = () => setOpen(null);
  const unconfigured = PROVIDER_NAMES.filter((name) => !setup.providers.some((p) => p.provider === name));

  const listing = setup.providers.filter((p) => AI_PROVIDERS[p.provider].listsModels);
  const saved = () => {
    close();
    void setup.load();
  };

  /** Chat models are picked from the provider's list, when it has one. */
  const addModel = (kind: AIModelKind, provider?: AIProviderName) => {
    // A key added just now isn't in `listing` yet.
    const from = provider ?? (listing.find((p) => p.enabled) ?? listing[0])?.provider;
    const lists = kind === 'chat' && from && AI_PROVIDERS[from].listsModels;
    setOpen(lists ? { sheet: 'pick', provider: from } : { sheet: 'model', kind, provider });
  };

  if (setup.loading) {
    return (
      <Card>
        <Caption>Loading your AI setup…</Caption>
      </Card>
    );
  }

  const onKeySaved = async (provider: AIProviderName, added: boolean) => {
    close();
    await setup.load();
    // A new key does nothing without a model: offer the first one straight away.
    if (added) addModel(AI_PROVIDERS[provider].decisionModel ? 'decision' : 'chat', provider);
  };

  return (
    <View style={layout.gapXl}>
      <AIKeyList
        setup={setup}
        canAdd={unconfigured.length > 0}
        onAdd={() => setOpen({ sheet: 'key' })}
        onOpen={(key) => setOpen({ sheet: 'keyActions', key })}
      />

      {MODEL_KINDS.map((kindInfo) => (
        <AIModelList
          key={kindInfo.kind}
          setup={setup}
          kindInfo={kindInfo}
          onAdd={() => addModel(kindInfo.kind)}
          onOpen={(model) => setOpen({ sheet: 'actions', model })}
        />
      ))}

      {open?.sheet === 'actions' ? (
        <ModelActionsSheet
          model={open.model}
          setup={setup}
          onEdit={() => setOpen({ sheet: 'model', kind: open.model.kind, saved: open.model })}
          onPrivacy={() => setOpen({ sheet: 'privacy', model: open.model })}
          onClose={close}
        />
      ) : null}
      {open?.sheet === 'privacy' ? (
        <ModelPrivacySheet
          model={open.model}
          name={open.model.slug}
          note="What you change here is for this model only; the rest follows its key."
          save={(privacy) => llmApi.setPrivacy(open.model.id, privacy)}
          onClose={close}
          onSaved={saved}
        />
      ) : null}
      {open?.sheet === 'keyActions' ? (
        <KeyActionsSheet
          provider={open.key}
          setup={setup}
          onReplace={() => setOpen({ sheet: 'key', existing: open.key })}
          onPrivacy={() => setOpen({ sheet: 'keyPrivacy', key: open.key })}
          onClose={close}
        />
      ) : null}
      {open?.sheet === 'keyPrivacy' ? (
        <ModelPrivacySheet
          model={{
            provider: open.key.provider,
            slug: '',
            kind: AI_PROVIDERS[open.key.provider].decisionModel ? 'decision' : 'chat',
            privacy: open.key.privacy
          }}
          name={`Every ${AI_PROVIDERS[open.key.provider].label} model`}
          note="Applies to all models on this key, unless a model has its own setting."
          save={(privacy) => llmApi.setProviderPrivacy(open.key.provider, privacy)}
          onClose={close}
          onSaved={saved}
        />
      ) : null}
      {open?.sheet === 'pick' ? (
        <ModelPickerSheet
          names={listing.map((p) => p.provider)}
          provider={open.provider}
          setup={setup}
          onTypeName={(provider) => setOpen({ sheet: 'model', kind: 'chat', provider })}
          onSaved={saved}
          onClose={close}
        />
      ) : null}
      {open?.sheet === 'key' ? (
        <AIKeySheet
          existing={open.existing}
          unconfigured={unconfigured}
          onSaved={(provider) => void onKeySaved(provider, !open.existing)}
          onClose={close}
        />
      ) : null}
      {open?.sheet === 'model' ? (
        <AIModelSheet
          kind={open.kind}
          saved={open.saved}
          provider={open.provider}
          setup={setup}
          onSaved={saved}
          onClose={close}
        />
      ) : null}
    </View>
  );
}
