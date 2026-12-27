import { useState } from 'react';
import { Alert, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { layout } from '../../../components/layout';
import { Sheet } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { errorText } from '../../../utils/errors';
import { AI_PROVIDERS, llmApi, type AIProvider, type AIProviderName } from '../llmSetup';
import { Field } from './setupParts';

/** Adds a key for one of the `unconfigured` providers, or replaces the `existing` one. */
export function AIKeySheet({
  existing,
  unconfigured,
  onSaved,
  onClose
}: {
  existing?: AIProvider;
  unconfigured: AIProviderName[];
  onSaved: (provider: AIProviderName) => void;
  onClose: () => void;
}) {
  const editing = Boolean(existing);
  const [provider, setProvider] = useState(existing?.provider ?? unconfigured[0]);
  const [apiKey, setApiKey] = useState('');
  const [baseUrl, setBaseUrl] = useState(existing?.baseUrl ?? '');
  const [saving, setSaving] = useState(false);
  const info = AI_PROVIDERS[provider];

  const submit = async () => {
    const key = apiKey.trim();
    setSaving(true);
    try {
      await llmApi.saveProvider(provider, {
        // Left blank while editing = keep the saved key.
        apiKey: editing && !key ? undefined : key,
        baseUrl: info.selfHosted ? baseUrl.trim() : undefined,
        enabled: existing?.enabled ?? true
      });
      onSaved(provider);
    } catch (err) {
      Alert.alert(`Could not save the ${info.label} key`, errorText(err, 'Try again.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Sheet
      visible
      title={editing ? `Replace ${info.label} key` : 'Add a key'}
      onClose={onClose}
      footer={
        <Button
          disabled={saving || (!editing && !info.selfHosted && !apiKey.trim())}
          onPress={() => void submit()}
        >
          {saving ? 'Saving…' : 'Save key'}
        </Button>
      }
    >
      <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={layout.gapLg}>
        {!editing ? (
          <View style={layout.wrap}>
            {unconfigured.map((name) => (
              <Pressable
                key={name}
                accessibilityRole="button"
                accessibilityState={{ selected: provider === name }}
                style={[styles.segment, provider === name && layout.tintPrimary]}
                onPress={() => setProvider(name)}
              >
                <AppText variant="caption" weight="medium" tone={provider === name ? 'primary' : 'muted'}>
                  {AI_PROVIDERS[name].label}
                </AppText>
              </Pressable>
            ))}
          </View>
        ) : null}
        <Field
          label={info.selfHosted ? 'API key (optional)' : 'API key'}
          value={apiKey}
          secureTextEntry
          placeholder={editing ? 'Leave blank to keep the saved key' : undefined}
          onChangeText={setApiKey}
        />
        {info.selfHosted ? (
          <Field
            label="Server URL"
            value={baseUrl}
            placeholder={info.serverPlaceholder}
            keyboardType="url"
            onChangeText={setBaseUrl}
          />
        ) : null}
      </ScrollView>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  segment: { paddingHorizontal: spacing.md, paddingVertical: spacing.sm, borderRadius: radii.full, backgroundColor: colors.surfaceStrong }
});
