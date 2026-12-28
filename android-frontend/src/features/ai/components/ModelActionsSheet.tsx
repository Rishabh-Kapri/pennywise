import { View } from 'react-native';
import { Button } from '../../../components/Button';
import { layout } from '../../../components/layout';
import { Sheet } from '../../../components/Sheet';
import { confirmDestructive } from '../../../utils/confirm';
import { AI_PROVIDERS, EMBEDDING_SWITCH_WARNING, llmApi, type AIModel } from '../llmSetup';
import { privacyTasks } from '../modelPrivacy';
import type { AISetup } from '../useAISetup';

/** What can be done to a model. Every choice closes the sheet first. */
export function ModelActionsSheet({
  model,
  setup,
  onEdit,
  onPrivacy,
  onClose
}: {
  model: AIModel;
  setup: AISetup;
  onEdit: () => void;
  onPrivacy: () => void;
  onClose: () => void;
}) {
  const { act } = setup;
  const list = setup.models.filter((m) => m.kind === model.kind);
  const index = list.findIndex((m) => m.id === model.id);
  const canMoveUp = !model.isDefault && index > 0 && !list[index - 1].isDefault;
  const canMoveDown = !model.isDefault && index >= 0 && index < list.length - 1;

  const move = (direction: -1 | 1) => {
    const ids = list.map((m) => m.id);
    [ids[index], ids[index + direction]] = [ids[index + direction], ids[index]];
    onClose();
    void act('Could not change the order', () => llmApi.reorder(model.kind, ids));
  };

  return (
    <Sheet visible title={model.slug} subtitle={AI_PROVIDERS[model.provider].label} onClose={onClose}>
      <View style={layout.gapSm}>
        <Button
          variant="secondary"
          disabled={setup.testing !== null}
          onPress={() => {
            onClose();
            void setup.runTest(model);
          }}
        >
          Test
        </Button>
        {!model.isDefault && model.enabled ? (
          <Button
            variant="secondary"
            onPress={() => {
              const apply = () => void act('Could not change the default', () => llmApi.setDefault(model.id));
              onClose();
              if (model.kind === 'embedding') confirmDestructive('Switch embedding model', EMBEDDING_SWITCH_WARNING, 'Switch', apply);
              else apply();
            }}
          >
            Make default
          </Button>
        ) : null}
        <Button
          variant="secondary"
          onPress={() => {
            onClose();
            void act(`Could not ${model.enabled ? 'disable' : 'enable'} the model`, () =>
              llmApi.setEnabled(model.id, !model.enabled)
            );
          }}
        >
          {model.enabled ? 'Disable' : 'Enable'}
        </Button>
        {canMoveUp ? <Button variant="secondary" onPress={() => move(-1)}>Move up</Button> : null}
        {canMoveDown ? <Button variant="secondary" onPress={() => move(1)}>Move down</Button> : null}
        <Button
          variant="secondary"
          onPress={() => {
            onClose();
            onEdit();
          }}
        >
          Edit
        </Button>
        {privacyTasks(model.kind).length ? (
          <Button
            variant="secondary"
            onPress={() => {
              onClose();
              onPrivacy();
            }}
          >
            Privacy
          </Button>
        ) : null}
        <Button
          variant="danger"
          onPress={() => {
            onClose();
            confirmDestructive('Remove model', `Remove ${model.slug}? Pipeline steps that used it go back to your default.`, 'Remove', () =>
              void act('Could not remove the model', () => llmApi.deleteModel(model.id))
            );
          }}
        >
          Remove
        </Button>
      </View>
    </Sheet>
  );
}
