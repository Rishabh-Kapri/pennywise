import { useEffect, useState } from 'react';
import { ScrollView, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { layout } from '../../../components/layout';
import { Sheet } from '../../../components/Sheet';
import { errorText } from '../../../utils/errors';
import { llmApi, usableModels, type AIModel } from '../../ai/llmSetup';
import { privacyRule } from '../../ai/modelPrivacy';
import { ChoiceRow } from '../../jobs/components/ReviewParts';
import { NO_MODELS, overrideNote, pickAction, PICK_LABEL, PICK_NOTE, type ReadWith } from '../reading';

const keptFromReceipts = (model: AIModel) => privacyRule(model, model.privacy, 'receipts').mode === 'off';

/** Picks one of the owner's models for one receipt, past its privacy settings if they say so. */
export function ReadWithModelSheet({ onRead, onClose }: { onRead: (pick: ReadWith) => void; onClose: () => void }) {
  const [models, setModels] = useState<AIModel[] | null>(null);
  const [modelId, setModelId] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    let current = true;
    Promise.all([llmApi.providers(), llmApi.models()])
      .then(([providers, all]) => {
        if (current) setModels(usableModels(providers ?? [], all ?? []).filter((m) => m.kind === 'chat'));
      })
      .catch((err: unknown) => {
        if (current) setError(errorText(err, "Couldn't load your models. Try again."));
      });
    return () => {
      current = false;
    };
  }, []);

  const model = models?.find((m) => m.id === modelId);
  const blocked = Boolean(model && keptFromReceipts(model));

  return (
    <Sheet
      visible
      title={PICK_LABEL}
      onClose={onClose}
      footer={
        <Button
          disabled={!model}
          onPress={() => model && onRead({ modelId: model.id, ...(blocked ? { ignorePrivacy: true } : {}) })}
        >
          {pickAction(blocked)}
        </Button>
      }
    >
      <ScrollView contentContainerStyle={layout.gapLg} showsVerticalScrollIndicator={false}>
        <Caption>{error || (models?.length === 0 ? NO_MODELS : models ? PICK_NOTE : 'Loading your models…')}</Caption>
        <View>
          {models?.map((m, index) => (
            <ChoiceRow
              key={m.id}
              label={keptFromReceipts(m) ? `${m.slug} (kept from receipts)` : m.slug}
              selected={m.id === modelId}
              divider={index > 0}
              onPress={() => setModelId(m.id)}
            />
          ))}
        </View>
        {model && blocked ? <AppText variant="caption">{overrideNote(model.slug)}</AppText> : null}
      </ScrollView>
    </Sheet>
  );
}
