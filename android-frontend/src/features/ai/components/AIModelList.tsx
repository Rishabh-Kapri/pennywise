import { Pressable, StyleSheet, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { layout } from '../../../components/layout';
import { spacing } from '../../../theme';
import { servesKind, type AIModel, type MODEL_KINDS } from '../llmSetup';
import { describeLimits } from '../listedModels';
import { describePricing } from '../modelPricing';
import { describePrivacy } from '../modelPrivacy';
import type { AISetup } from '../useAISetup';
import { Mark, Pill, rowStyles, type Tone } from './setupParts';

function statusPill(model: AIModel, testing: boolean, error?: string | null): { label: string; tone: Tone } {
  if (testing) return { label: 'Testing', tone: 'neutral' };
  if (error) return { label: 'Failing', tone: 'bad' };
  if (model.lastVerifiedAt) return { label: 'Working', tone: 'good' };
  return { label: 'Not tested', tone: 'neutral' };
}

function ModelRow({
  model,
  noun,
  divided,
  testing,
  error,
  onPress
}: {
  model: AIModel;
  noun: string;
  divided: boolean;
  testing: boolean;
  error?: string | null;
  onPress: () => void;
}) {
  const pill = statusPill(model, testing, error);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${model.slug} ${noun}`}
      style={({ pressed }) => [
        rowStyles.row,
        divided && layout.dividerTop,
        pressed && layout.pressed,
        !model.enabled && rowStyles.off
      ]}
      onPress={onPress}
    >
      <Mark provider={model.provider} />
      <View style={rowStyles.rowText}>
        <AppText weight="medium" numberOfLines={1}>{model.slug}</AppText>
        <View style={styles.pills}>
          {model.isDefault ? <Pill label="Default" tone="accent" /> : null}
          {!model.enabled ? <Pill label="Disabled" tone="neutral" /> : null}
          <Pill {...pill} />
        </View>
        {model.endpoint ? (
          <AppText variant="caption" tone="faint" numberOfLines={1}>{model.endpoint}</AppText>
        ) : null}
        {describePricing(model) ? (
          <AppText variant="caption" tone="faint" numberOfLines={1}>{describePricing(model)}</AppText>
        ) : null}
        {describeLimits(model) ? (
          <AppText variant="caption" tone="faint" numberOfLines={1}>{describeLimits(model)}</AppText>
        ) : null}
        {describePrivacy(model) ? (
          <AppText variant="caption" tone="faint" numberOfLines={2}>{describePrivacy(model)}</AppText>
        ) : null}
        {error && !testing ? (
          <AppText variant="caption" tone="danger" numberOfLines={3}>{error}</AppText>
        ) : null}
      </View>
    </Pressable>
  );
}

/** The user's models of one kind, in the order they are tried. */
export function AIModelList({
  setup,
  kindInfo,
  onAdd,
  onOpen
}: {
  setup: AISetup;
  kindInfo: (typeof MODEL_KINDS)[number];
  onAdd: () => void;
  onOpen: (model: AIModel) => void;
}) {
  const { kind, title, description, noun, empty } = kindInfo;
  const list = setup.models.filter((m) => m.kind === kind);
  const canAdd = setup.providers.some((p) => servesKind(kind, p.provider));
  return (
    <View style={layout.gapMd}>
      <View style={layout.rowMd}>
        <View style={layout.grow}>
          <AppText variant="heading">{title}</AppText>
          <Caption>{description}</Caption>
        </View>
        <Button size="sm" variant="secondary" disabled={!canAdd} onPress={onAdd}>
          Add
        </Button>
      </View>
      {list.length === 0 ? (
        <Caption>
          {canAdd ? empty : kind === 'embedding' ? 'Add an OpenRouter or Ollama key first.' : 'Add a key first.'}
        </Caption>
      ) : (
        <Card style={rowStyles.list}>
          {list.map((model, index) => (
            <ModelRow
              key={model.id}
              model={model}
              noun={noun}
              divided={index > 0}
              testing={setup.testing === model.id}
              error={setup.errorOf(model)}
              onPress={() => onOpen(model)}
            />
          ))}
        </Card>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  pills: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.xs }
});
