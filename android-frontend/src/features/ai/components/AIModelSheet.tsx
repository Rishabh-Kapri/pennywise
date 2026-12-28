import { useState } from 'react';
import { Alert, Modal, ScrollView, StyleSheet, Switch, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { layout } from '../../../components/layout';
import { PickerField, PickerOverlay } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { errorText } from '../../../utils/errors';
import {
  EMBEDDING_SWITCH_WARNING,
  MODEL_KINDS,
  defaultEndpoint,
  defaultSlug,
  llmApi,
  servesKind,
  type AIModel,
  type AIModelKind,
  type AIProvider,
  type AIProviderName
} from '../llmSetup';
import { DEFAULT_CONTEXT, limitFields, limitsProblem, sameLimits, toLimits, type LimitFields } from '../listedModels';
import { EMPTY_PRICES, priceFields, pricesValid, samePricing, toPricing, type PriceFields } from '../modelPricing';
import { keyLabel, type AISetup } from '../useAISetup';
import { Field } from './setupParts';

interface ModelForm {
  provider: AIProviderName | '';
  slug: string;
  endpoint: string;
  /** Dollars as typed; blank is no price. */
  prices: PriceFields;
  limits: LimitFields;
  makeDefault: boolean;
}

function startForm(kind: AIModelKind, saved?: AIModel, provider?: AIProviderName): ModelForm {
  if (saved) {
    return {
      provider: saved.provider,
      slug: saved.slug,
      endpoint: saved.endpoint ?? '',
      prices: priceFields(saved),
      limits: limitFields(saved),
      makeDefault: false
    };
  }
  return {
    provider: provider ?? '',
    slug: provider ? defaultSlug(kind, provider) : '',
    endpoint: provider ? defaultEndpoint(kind, provider) : '',
    prices: EMPTY_PRICES,
    limits: limitFields(),
    makeDefault: false
  };
}

/** The provider a new model of this kind starts on. */
function firstProvider(providers: AIProvider[], kind: AIModelKind) {
  const eligible = providers.filter((p) => servesKind(kind, p.provider));
  return (eligible.find((p) => p.enabled) ?? eligible[0])?.provider;
}

/** Adds a model of a kind, or edits the `saved` one. Models are tested before they're saved. */
export function AIModelSheet({
  kind,
  saved,
  provider,
  setup,
  onSaved,
  onClose
}: {
  kind: AIModelKind;
  /** When editing: what was saved, so a price-only change skips the test call. */
  saved?: AIModel;
  /** the provider to start on, if not the first that serves the kind */
  provider?: AIProviderName;
  setup: AISetup;
  onSaved: () => void;
  onClose: () => void;
}) {
  const { providers, models } = setup;
  const [form, setForm] = useState(() => startForm(kind, saved, provider ?? firstProvider(providers, kind)));
  const [pickingKey, setPickingKey] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const update = (patch: Partial<ModelForm>) => setForm({ ...form, ...patch });
  const setLimit = (patch: Partial<LimitFields>) => update({ limits: { ...form.limits, ...patch } });
  const setPrice = (patch: Partial<PriceFields>) => update({ prices: { ...form.prices, ...patch } });

  const submit = async () => {
    if (!form.provider) return;
    setSaving(true);
    setError(null);
    try {
      const endpoint = kind === 'decision' ? form.endpoint.trim() : undefined;
      if (!pricesValid(form.prices)) {
        setError('Prices must be numbers of dollars, 0 or more.');
        return;
      }
      const problem = kind === 'chat' && limitsProblem(form.limits);
      if (problem) {
        setError(problem);
        return;
      }
      const slugChanged =
        !saved || form.slug.trim() !== saved.slug || (endpoint ?? '') !== (saved.endpoint ?? '');
      let id = saved?.id;
      // Changing only the price needs no test call.
      if (saved && slugChanged) {
        await llmApi.updateModel(saved.id, { slug: form.slug.trim(), endpoint });
      } else if (!saved) {
        const created = await llmApi.createModel({
          provider: form.provider,
          kind,
          slug: form.slug.trim(),
          endpoint,
          makeDefault: form.makeDefault
        });
        id = created.id;
      }
      const pricing = toPricing(form.prices);
      if (id && !samePricing(pricing, saved ?? {})) {
        try {
          // The server reprices this model's earlier calls without a provider cost.
          await llmApi.setPricing(id, pricing);
        } catch (err) {
          Alert.alert("Couldn't save the price", errorText(err, 'Try again.'));
        }
      }
      const limits = toLimits(form.limits);
      if (id && !sameLimits(limits, saved ?? {})) {
        try {
          await llmApi.setLimits(id, limits);
        } catch (err) {
          Alert.alert("Couldn't save the token limits", errorText(err, 'Try again.'));
        }
      }
      onSaved();
    } catch (err) {
      // A failed test (422) is the common case: show it next to the fields.
      setError(errorText(err, 'Could not save the model.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal visible transparent statusBarTranslucent navigationBarTranslucent animationType="slide" onRequestClose={onClose}>
      <SheetOverlay
        title={`${saved ? 'Edit' : 'Add a'} ${MODEL_KINDS.find((k) => k.kind === kind)?.noun}`}
        onClose={onClose}
        footer={
          <Button
            disabled={saving || !form.provider || !form.slug.trim() || (kind === 'decision' && !form.endpoint.trim())}
            onPress={() => void submit()}
          >
            {saving ? 'Testing…' : 'Test and save'}
          </Button>
        }
      >
        <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={layout.gapLg}>
          {saved ? (
            <Caption>{keyLabel(providers, form.provider)}. To use another key, add the model again.</Caption>
          ) : (
            <PickerField
              label="Key"
              value={keyLabel(providers, form.provider)}
              placeholder="Choose a key"
              onPress={() => setPickingKey(true)}
            />
          )}
          <Field
            label="Model"
            value={form.slug}
            placeholder={kind === 'decision' ? 'provider/model' : undefined}
            onChangeText={(slug) => update({ slug })}
          />
          {kind === 'decision' ? (
            <Field
              label="Endpoint"
              value={form.endpoint}
              placeholder="https://…/decisions"
              keyboardType="url"
              hint="https only; plain http works only for a server on your own network."
              onChangeText={(endpoint) => update({ endpoint })}
            />
          ) : null}
          <Field
            label="Cost per call (USD)"
            value={form.prices.perCall}
            placeholder="Not set"
            keyboardType="decimal-pad"
            hint="For providers that charge per request, like TypeSafe. Failed calls aren't charged."
            onChangeText={(perCall) => setPrice({ perCall })}
          />
          <Field
            label="Input cost (USD / 1M tokens)"
            value={form.prices.inputPerMillion}
            placeholder="Not set"
            keyboardType="decimal-pad"
            onChangeText={(inputPerMillion) => setPrice({ inputPerMillion })}
          />
          <Field
            label="Output cost (USD / 1M tokens)"
            value={form.prices.outputPerMillion}
            placeholder="Not set"
            keyboardType="decimal-pad"
            hint="Used only when the provider reports no cost. Saving a price reprices this model's earlier calls."
            onChangeText={(outputPerMillion) => setPrice({ outputPerMillion })}
          />
          {kind === 'chat' ? (
            <Field
              label="Longest reply (tokens)"
              value={form.limits.reply}
              placeholder="No limit"
              keyboardType="number-pad"
              hint="For the assistant. A model's thinking counts too, so a low limit can cut an answer short."
              onChangeText={(reply) => setLimit({ reply })}
            />
          ) : null}
          {kind === 'chat' && form.provider === 'ollama' ? (
            <Field
              label="Context size (tokens)"
              value={form.limits.context}
              placeholder={String(DEFAULT_CONTEXT)}
              keyboardType="number-pad"
              hint="How much the model reads and writes at once. More needs more memory on your server."
              onChangeText={(context) => setLimit({ context })}
            />
          ) : null}
          {kind !== 'chat' ? (
            <View style={styles.warning}>
              <AppText variant="caption">
                {kind === 'decision'
                  ? 'This provider must serve decision models at this endpoint. Your key is sent to this address, so only use one you trust.'
                  : `The model must return 1024 dimensions. ${EMBEDDING_SWITCH_WARNING}`}
              </AppText>
            </View>
          ) : null}
          {!saved && models.some((m) => m.kind === kind) ? (
            <View style={layout.rowMd}>
              <AppText style={layout.grow}>Make this the default</AppText>
              <Switch value={form.makeDefault} onValueChange={(makeDefault) => update({ makeDefault })} />
            </View>
          ) : null}
          {error ? (
            <View style={styles.error}>
              <AppText variant="caption" tone="danger">{error}</AppText>
            </View>
          ) : null}
        </ScrollView>
      </SheetOverlay>
      {pickingKey ? (
        <PickerOverlay
          title="Key"
          options={providers
            .filter((p) => servesKind(kind, p.provider))
            .map((p) => ({
              id: p.provider,
              label: keyLabel(providers, p.provider) ?? p.provider,
              sublabel: p.apiKeyHint ? `••••${p.apiKeyHint}` : undefined
            }))}
          selectedId={form.provider}
          onClose={() => setPickingKey(false)}
          onSelect={(id) => {
            setPickingKey(false);
            if (!id) return;
            const provider = id as AIProviderName;
            update({
              provider,
              slug: defaultSlug(kind, provider) || form.slug,
              endpoint: defaultEndpoint(kind, provider) || form.endpoint
            });
          }}
        />
      ) : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
  warning: { padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.warningMuted },
  error: { padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.dangerMuted }
});
