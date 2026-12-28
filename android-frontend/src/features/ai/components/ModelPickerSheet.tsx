import { useEffect, useState } from 'react';
import { Alert, Pressable, ScrollView, StyleSheet, Switch, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { layout } from '../../../components/layout';
import { Sheet } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { errorText } from '../../../utils/errors';
import { describeListed, findListed, LISTED_AT_ONCE, MAX_PICKED, type ListedModel } from '../listedModels';
import { AI_PROVIDERS, llmApi, type AIProviderName } from '../llmSetup';
import type { AISetup } from '../useAISetup';
import { Field } from './setupParts';

/** Adds chat models by ticking them on the provider's own list. */
export function ModelPickerSheet({
  names,
  provider: first,
  setup,
  onTypeName,
  onSaved,
  onClose
}: {
  /** The keys whose provider has a list. */
  names: AIProviderName[];
  provider: AIProviderName;
  setup: AISetup;
  onTypeName: (provider: AIProviderName) => void;
  onSaved: () => void;
  onClose: () => void;
}) {
  const [provider, setProvider] = useState(first);
  /** The list and whose it is, so an old answer is never shown for another key. */
  const [loaded, setLoaded] = useState<{ provider: AIProviderName; models: ListedModel[]; error?: string } | null>(null);
  const [query, setQuery] = useState('');
  const [all, setAll] = useState(false);
  const [picked, setPicked] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let live = true;
    llmApi
      .listed(provider)
      .then((models) => live && setLoaded({ provider, models: models ?? [] }))
      .catch((err) => live && setLoaded({ provider, models: [], error: errorText(err, 'Could not get the list.') }));
    return () => {
      live = false;
    };
  }, [provider]);

  const list = loaded?.provider === provider ? loaded : null;
  const found = findListed(list?.models ?? [], query, all);
  const added = new Set(setup.models.filter((m) => m.kind === 'chat' && m.provider === provider).map((m) => m.slug));
  const { label } = AI_PROVIDERS[provider];

  const add = async () => {
    setSaving(true);
    try {
      await llmApi.addListed(provider, picked);
      onSaved();
    } catch (err) {
      Alert.alert('Could not add the models', errorText(err, 'Try again.'));
      setSaving(false);
    }
  };

  return (
    <Sheet
      visible
      title="Add chat models"
      onClose={onClose}
      footer={
        <View style={layout.gapSm}>
          <Button disabled={saving || picked.length === 0} onPress={() => void add()}>
            {saving ? 'Adding…' : picked.length > 1 ? `Add ${picked.length} models` : 'Add model'}
          </Button>
          <Button variant="secondary" disabled={saving} onPress={() => onTypeName(provider)}>
            Type a name instead
          </Button>
        </View>
      }
    >
      <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={layout.gapLg}>
        {names.length > 1 ? (
          <View style={styles.keys} accessibilityRole="radiogroup" accessibilityLabel="Key">
            {names.map((name) => (
              <Pressable
                key={name}
                accessibilityRole="radio"
                accessibilityState={{ checked: name === provider }}
                style={[styles.key, name === provider && layout.tintPrimary]}
                onPress={() => {
                  setProvider(name);
                  setPicked([]);
                }}
              >
                <AppText variant="caption" weight="medium" tone={name === provider ? 'primary' : 'muted'}>
                  {AI_PROVIDERS[name].label}
                </AppText>
              </Pressable>
            ))}
          </View>
        ) : null}
        <Field label="Search models" value={query} placeholder="Name or maker" onChangeText={setQuery} />
        <View style={layout.rowMd}>
          <AppText style={layout.fill}>Only ones that work with the assistant</AppText>
          <Switch
            accessibilityLabel="Only ones that work with the assistant"
            value={!all}
            onValueChange={(only) => setAll(!only)}
            trackColor={{ true: colors.primary, false: colors.surfaceStrong }}
          />
        </View>
        {!list ? <Caption>Getting {label}&apos;s models…</Caption> : null}
        {list?.error ? <AppText variant="caption" tone="danger">{list.error} You can still type a model&apos;s name.</AppText> : null}
        {list && !list.error ? (
          <View>
            {found.slice(0, LISTED_AT_ONCE).map((model, index) => {
              const isAdded = added.has(model.slug);
              const isPicked = picked.includes(model.slug);
              return (
                <Pressable
                  key={model.slug}
                  accessibilityRole="checkbox"
                  accessibilityState={{ checked: isAdded || isPicked, disabled: isAdded }}
                  disabled={isAdded || (!isPicked && picked.length >= MAX_PICKED)}
                  style={[styles.row, index > 0 && layout.dividerTop, isAdded && styles.added]}
                  onPress={() => setPicked(isPicked ? picked.filter((slug) => slug !== model.slug) : [...picked, model.slug])}
                >
                  <View style={[styles.box, (isAdded || isPicked) && styles.boxOn]}>
                    {isAdded || isPicked ? <AppText variant="caption" style={styles.tick}>✓</AppText> : null}
                  </View>
                  <View style={layout.fill}>
                    <AppText>{model.slug}</AppText>
                    <Caption>{isAdded ? 'Added' : describeListed(model)}</Caption>
                  </View>
                </Pressable>
              );
            })}
            <Caption>
              {found.length === 0
                ? 'No models match.'
                : found.length > LISTED_AT_ONCE
                  ? `Showing ${LISTED_AT_ONCE} of ${found.length}. Search to see the others.`
                  : ''}
            </Caption>
          </View>
        ) : null}
      </ScrollView>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  keys: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },
  key: { paddingHorizontal: spacing.md, paddingVertical: spacing.sm, borderRadius: radii.full, backgroundColor: colors.surfaceStrong },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md, paddingVertical: spacing.md },
  added: { opacity: 0.55 },
  box: {
    width: 22,
    height: 22,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radii.sm,
    backgroundColor: colors.surfaceStrong
  },
  boxOn: { backgroundColor: colors.primary },
  tick: { color: colors.background }
});
