import { View } from 'react-native';
import { Button } from '../../../components/Button';
import { layout } from '../../../components/layout';
import { Sheet } from '../../../components/Sheet';
import { confirmDestructive } from '../../../utils/confirm';
import { AI_PROVIDERS, llmApi, type AIProvider } from '../llmSetup';
import type { AISetup } from '../useAISetup';

/** What can be done to a key. Every choice closes the sheet first. */
export function KeyActionsSheet({
  provider,
  setup,
  onReplace,
  onPrivacy,
  onClose
}: {
  provider: AIProvider;
  setup: AISetup;
  onReplace: () => void;
  onPrivacy: () => void;
  onClose: () => void;
}) {
  const { models, act } = setup;
  const { label } = AI_PROVIDERS[provider.provider];
  const count = models.filter((m) => m.providerId === provider.id).length;
  const also = count > 0 ? ` and the ${count === 1 ? 'model' : `${count} models`} that use it` : '';
  const choose = (action: () => void) => () => {
    onClose();
    action();
  };

  return (
    <Sheet visible title={`${label} key`} onClose={onClose}>
      <View style={layout.gapSm}>
        <Button variant="secondary" onPress={choose(onPrivacy)}>Privacy</Button>
        <Button variant="secondary" onPress={choose(onReplace)}>Replace key</Button>
        <Button
          variant="secondary"
          onPress={choose(() =>
            void act('Could not update the key', () =>
              llmApi.saveProvider(provider.provider, { baseUrl: provider.baseUrl, enabled: !provider.enabled })
            )
          )}
        >
          {provider.enabled ? 'Disable' : 'Enable'}
        </Button>
        <Button
          variant="danger"
          onPress={choose(() =>
            confirmDestructive('Remove key', `Remove your ${label} key${also}?`, 'Remove', () =>
              void act('Could not remove the key', () => llmApi.deleteProvider(provider.provider))
            )
          )}
        >
          Remove
        </Button>
      </View>
    </Sheet>
  );
}
