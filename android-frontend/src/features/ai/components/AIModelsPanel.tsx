import { useState } from 'react';
import { View } from 'react-native';
import { Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { layout } from '../../../components/layout';
import {
  AI_PROVIDERS,
  MODEL_KINDS,
  PROVIDER_NAMES,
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
import { ModelActionsSheet } from './ModelActionsSheet';
import { ModelPrivacySheet } from './ModelPrivacySheet';

type OpenSheet =
  | { sheet: 'key'; existing?: AIProvider }
  | { sheet: 'model'; kind: AIModelKind; saved?: AIModel; provider?: AIProviderName }
  | { sheet: 'actions' | 'privacy'; model: AIModel }
  | null;

/** The user's AI keys and the models run with them. */
export function AIModelsPanel() {
  const setup = useAISetup();
  const [open, setOpen] = useState<OpenSheet>(null);
  const close = () => setOpen(null);
  const unconfigured = PROVIDER_NAMES.filter((name) => !setup.providers.some((p) => p.provider === name));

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
    if (added) setOpen({ sheet: 'model', kind: AI_PROVIDERS[provider].decisionModel ? 'decision' : 'chat', provider });
  };

  return (
    <View style={layout.gapXl}>
      <AIKeyList
        setup={setup}
        canAdd={unconfigured.length > 0}
        onAdd={() => setOpen({ sheet: 'key' })}
        onReplace={(existing) => setOpen({ sheet: 'key', existing })}
      />

      {MODEL_KINDS.map((kindInfo) => (
        <AIModelList
          key={kindInfo.kind}
          setup={setup}
          kindInfo={kindInfo}
          onAdd={() => setOpen({ sheet: 'model', kind: kindInfo.kind })}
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
          onClose={close}
          onSaved={() => {
            close();
            void setup.load();
          }}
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
          onSaved={() => {
            close();
            void setup.load();
          }}
          onClose={close}
        />
      ) : null}
    </View>
  );
}
