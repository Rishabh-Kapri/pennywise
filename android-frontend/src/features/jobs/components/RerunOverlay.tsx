import { useState } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { SheetOverlay } from '../../../components/Sheet';
import { spacing } from '../../../theme';
import type { RerunOptions } from '../hooks/useRerunOptions';
import { RERUN_STEPS, rerunChoice, stepAdapter } from '../reviewList';
import type { RerunInput, RerunStep } from '../types';
import { ChoiceRow } from './ReviewParts';

/** Where to start again from, and which model runs that step this time. Inside an open Modal. */
export function RerunOverlay({
  title,
  options,
  busy,
  onRun,
  onClose
}: {
  title: string;
  options: RerunOptions;
  busy: boolean;
  onRun: (choice: Omit<RerunInput, 'messageIds'>) => void;
  onClose: () => void;
}) {
  const [from, setFrom] = useState<RerunStep>('predict');
  const [modelId, setModelId] = useState('');
  const adapter = stepAdapter(options.steps, from);
  const models = adapter?.usesModel ? options.models.filter((model) => model.kind === adapter.modelKind) : [];

  return (
    <SheetOverlay
      title={title}
      onClose={onClose}
      footer={
        <Button disabled={busy} onPress={() => onRun({ from, ...rerunChoice(options.steps, from, modelId) })}>
          {busy ? 'Starting…' : title}
        </Button>
      }
    >
      <ScrollView contentContainerStyle={styles.body} showsVerticalScrollIndicator={false}>
        <View>
          <AppText variant="caption" muted>Start from</AppText>
          {RERUN_STEPS.map((step, index) => (
            <ChoiceRow
              key={step.id}
              label={step.label}
              selected={from === step.id}
              divider={index > 0}
              onPress={() => {
                setFrom(step.id);
                setModelId('');
              }}
            />
          ))}
        </View>
        {models.length > 0 ? (
          <View>
            <AppText variant="caption" muted>Model, this time only</AppText>
            <ChoiceRow label="Usual model" selected={modelId === ''} divider={false} onPress={() => setModelId('')} />
            {models.map((model) => (
              <ChoiceRow key={model.id} label={model.slug} selected={modelId === model.id} divider onPress={() => setModelId(model.id)} />
            ))}
          </View>
        ) : null}
      </ScrollView>
    </SheetOverlay>
  );
}

const styles = StyleSheet.create({
  body: { gap: spacing.lg }
});
