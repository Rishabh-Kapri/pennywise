import { Pressable, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { layout } from '../../../components/layout';
import { AI_PROVIDERS, type AIProvider } from '../llmSetup';
import type { AISetup } from '../useAISetup';
import { Mark, Pill, rowStyles } from './setupParts';

/** The user's keys, one row per provider. Tapping one offers what can be done to it. */
export function AIKeyList({
  setup,
  canAdd,
  onAdd,
  onOpen
}: {
  setup: AISetup;
  canAdd: boolean;
  onAdd: () => void;
  onOpen: (provider: AIProvider) => void;
}) {
  const { providers } = setup;

  return (
    <View style={layout.gapMd}>
      <View style={layout.rowMd}>
        <View style={layout.grow}>
          <AppText variant="heading">Keys</AppText>
          <Caption>One per provider. A key can back several models.</Caption>
        </View>
        {canAdd ? (
          <Button
            size="sm"
            variant="secondary"
            onPress={onAdd}
          >
            Add key
          </Button>
        ) : null}
      </View>
      {providers.length === 0 ? (
        <Caption>No keys yet. Add one to use your own AI.</Caption>
      ) : (
        <Card style={rowStyles.list}>
          {providers.map((provider, index) => (
            <Pressable
              key={provider.id}
              accessibilityRole="button"
              style={({ pressed }) => [
                rowStyles.row,
                index > 0 && layout.dividerTop,
                pressed && layout.pressed,
                !provider.enabled && rowStyles.off
              ]}
              onPress={() => onOpen(provider)}
            >
              <Mark provider={provider.provider} />
              <View style={rowStyles.rowText}>
                <AppText weight="medium" numberOfLines={1}>{AI_PROVIDERS[provider.provider].label}</AppText>
                <Caption numberOfLines={1}>
                  {provider.baseUrl || (provider.apiKeyHint ? `••••${provider.apiKeyHint}` : 'No key saved')}
                </Caption>
              </View>
              {!provider.enabled ? <Pill label="Disabled" tone="neutral" /> : null}
            </Pressable>
          ))}
        </Card>
      )}
    </View>
  );
}
