import { useState } from 'react';
import { Alert, Pressable, ScrollView, StyleSheet, Switch, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Sheet } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import type { AIModel } from '../llmSetup';
import { PRIVACY_INTRO, privacyModeLabel, privacyModes, privacyRule, privacyTasks, type ModelPrivacy } from '../modelPrivacy';
import { errorText } from '../../../utils/errors';

/** What one model, or every model on a key, may be sent, task by task. */
export function ModelPrivacySheet({
  model,
  name,
  note,
  save,
  onSaved,
  onClose
}: {
  /** The model, or a key's stand-in for all of its models. */
  model: Pick<AIModel, 'provider' | 'slug' | 'kind' | 'privacy'>;
  name: string;
  /** How a key's and a model's settings go together. */
  note: string;
  save: (privacy: ModelPrivacy) => Promise<unknown>;
  onSaved: () => void;
  onClose: () => void;
}) {
  const [privacy, setPrivacy] = useState<ModelPrivacy>(model.privacy ?? {});
  const [saving, setSaving] = useState(false);
  const assistant = privacyRule(model, privacy, 'assistant');

  const submit = async () => {
    setSaving(true);
    try {
      await save(privacy);
      onSaved();
    } catch (err) {
      Alert.alert('Could not save the privacy settings', errorText(err, 'Try again.'));
      setSaving(false);
    }
  };

  return (
    <Sheet
      visible
      title="What it can see"
      subtitle={name}
      onClose={onClose}
      footer={
        <Button disabled={saving} onPress={() => void submit()}>
          {saving ? 'Saving…' : 'Save'}
        </Button>
      }
    >
      <ScrollView contentContainerStyle={layout.gapLg}>
        <Caption>{note} {PRIVACY_INTRO}</Caption>
        {privacyTasks(model.kind).map(({ task, label, hint }) => (
          <View key={task} style={layout.gapXs}>
            <AppText weight="medium">{label}</AppText>
            <Caption>{hint}</Caption>
            <View style={styles.modes} accessibilityRole="radiogroup" accessibilityLabel={label}>
              {privacyModes(model, task).map((mode) => {
                const on = privacyRule(model, privacy, task).mode === mode;
                return (
                  <Pressable
                    key={mode}
                    accessibilityRole="radio"
                    accessibilityState={{ checked: on }}
                    style={[styles.mode, on && layout.tintPrimary]}
                    onPress={() => setPrivacy({ ...privacy, [task]: { ...privacyRule(model, privacy, task), mode } })}
                  >
                    <AppText variant="caption" weight="medium" tone={on ? 'primary' : 'muted'}>{privacyModeLabel(model, task, mode)}</AppText>
                  </Pressable>
                );
              })}
            </View>
          </View>
        ))}
        {model.kind === 'chat' && assistant.mode === 'exact' ? (
          <View style={layout.rowMd}>
            <AppText style={layout.fill}>Let the assistant read transaction notes</AppText>
            <Switch
              accessibilityLabel="Let the assistant read transaction notes"
              value={!!assistant.notes}
              onValueChange={(notes) => setPrivacy({ ...privacy, assistant: { ...assistant, notes } })}
              trackColor={{ true: colors.primary, false: colors.surfaceStrong }}
            />
          </View>
        ) : null}
      </ScrollView>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  modes: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm, marginTop: spacing.xs },
  mode: { paddingHorizontal: spacing.md, paddingVertical: spacing.sm, borderRadius: radii.full, backgroundColor: colors.surfaceStrong }
});
