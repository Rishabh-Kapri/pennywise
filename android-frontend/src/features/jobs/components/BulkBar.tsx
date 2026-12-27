import { useState } from 'react';
import { Alert, Modal, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { PickerModal } from '../../../components/Picker';
import { colors, radii, spacing } from '../../../theme';
import { errorText } from '../../ai/llmSetup';
import type { RerunOptions } from '../hooks/useRerunOptions';
import { useReviewChoices } from '../hooks/useReviewChoices';
import { plural } from '../jobText';
import { createFromReview, dismissMessage, rerunMessages } from '../reviewApi';
import { needsINR, prefill, toChoice } from '../reviewForm';
import { messageTitle } from '../reviewList';
import type { InboundMessage, RerunInput } from '../types';
import { RerunOverlay } from './RerunOverlay';
import { FormRow, TextAction } from './ReviewParts';

/** How many problems an alert spells out. */
const PROBLEMS_SHOWN = 3;

/**
 * Settles every selected message at once. Only payee and category are set
 * here; each message keeps its own amount, account and date.
 */
export function BulkBar({
  messages,
  options,
  onSettled
}: {
  messages: InboundMessage[];
  options: RerunOptions;
  /** The ones that went through. The rest stay selected. */
  onSettled: (done: InboundMessage[]) => void;
}) {
  const insets = useSafeAreaInsets();
  const choices = useReviewChoices();
  const [payeeName, setPayeeName] = useState('');
  const [categoryId, setCategoryId] = useState('');
  const [open, setOpen] = useState<'payee' | 'category' | 'rerun' | null>(null);
  const [progress, setProgress] = useState<string | null>(null);

  const count = messages.length;
  const busy = progress !== null;
  const disabled = busy || count === 0;
  const category = choices.categories.find((c) => c.id === categoryId);

  const report = (problems: string[]) => {
    if (problems.length === 0) return;
    const more = problems.length - PROBLEMS_SHOWN;
    Alert.alert(
      `${plural(problems.length, 'message', 'messages')} couldn't be done`,
      [...problems.slice(0, PROBLEMS_SHOWN), ...(more > 0 ? [`And ${more} more.`] : [])].join('\n\n')
    );
  };

  /** One request each, so one bad message doesn't stop the rest. */
  const each = async (work: (message: InboundMessage) => Promise<unknown>) => {
    const done: InboundMessage[] = [];
    const problems: string[] = [];
    for (const [index, message] of messages.entries()) {
      setProgress(`${index + 1} of ${count}…`);
      try {
        await work(message);
        done.push(message);
      } catch (err) {
        problems.push(`${messageTitle(message)}: ${errorText(err, 'it failed')}`);
      }
    }
    setProgress(null);
    onSettled(done);
    report(problems);
  };

  const create = () => {
    if (!payeeName || !categoryId) {
      Alert.alert('Choose a payee and a category', 'Every selected message gets them.');
      return;
    }
    void each(async (message) => {
      if (needsINR(message.review)) throw new Error('Open this message and enter the amount in INR.');
      if (!message.review?.draft) throw new Error("its details weren't read. Run it again instead.");
      const choice = toChoice({ ...prefill(message, choices.accounts, choices.categories), payeeName, categoryId });
      if (typeof choice === 'string') throw new Error(`${choice} Open it to fill that in.`);
      await createFromReview(message, choice);
    });
  };

  const dismiss = () =>
    Alert.alert(`Mark ${count} as not transactions?`, "They leave Review and won't come back here.", [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Not transactions', style: 'destructive', onPress: () => void each(dismissMessage) }
    ]);

  const rerun = async (choice: Omit<RerunInput, 'messageIds'>) => {
    setProgress('Starting…');
    try {
      const result = await rerunMessages({ messageIds: messages.map((m) => m.id), ...choice });
      const skipped = new Map((result.skipped ?? []).map((s) => [s.messageId, s.reason]));
      onSettled(messages.filter((m) => !skipped.has(m.id)));
      report(messages.filter((m) => skipped.has(m.id)).map((m) => `${messageTitle(m)}: ${skipped.get(m.id)}`));
    } catch (err) {
      Alert.alert("Couldn't run them again", errorText(err, 'Please try again.'));
    } finally {
      setProgress(null);
      setOpen(null);
    }
  };

  return (
    <View style={[styles.bar, { paddingBottom: insets.bottom + spacing.sm }]}>
      {count === 0 ? (
        <AppText variant="caption" muted style={styles.hint}>Tap messages, or select a whole group.</AppText>
      ) : (
        <View>
          <FormRow label={`Payee for ${count}`} value={payeeName} divider={false} onPress={() => setOpen('payee')} />
          <FormRow label={`Category for ${count}`} value={category?.name} onPress={() => setOpen('category')} />
        </View>
      )}
      <View style={styles.actions}>
        <Button style={styles.button} disabled={disabled} onPress={create}>{progress ?? `Create ${count || ''}`.trim()}</Button>
        <Button variant="secondary" style={styles.button} disabled={disabled} onPress={() => setOpen('rerun')}>
          {`Run ${count || ''} again`.replace('  ', ' ')}
        </Button>
      </View>
      <View style={styles.actions}>
        <TextAction tone="danger" disabled={disabled} onPress={dismiss}>Not transactions</TextAction>
      </View>

      <PickerModal
        visible={open === 'payee'}
        title="Payee"
        options={choices.payeeOptions}
        selectedId={payeeName}
        searchPlaceholder="Search or type a new payee"
        onSelect={(name) => {
          setPayeeName(name ?? '');
          setOpen(null);
        }}
        onCreate={(name) => {
          setPayeeName(name);
          setOpen(null);
        }}
        onClose={() => setOpen(null)}
      />
      <PickerModal
        visible={open === 'category'}
        title="Category"
        options={choices.categoryOptions}
        selectedId={categoryId}
        onSelect={(id) => {
          setCategoryId(id ?? '');
          setOpen(null);
        }}
        onClose={() => setOpen(null)}
      />
      {open === 'rerun' ? (
        <Modal visible transparent statusBarTranslucent navigationBarTranslucent animationType="slide" onRequestClose={() => setOpen(null)}>
          <RerunOverlay title={`Run ${count} again`} options={options} busy={busy} onRun={(choice) => void rerun(choice)} onClose={() => setOpen(null)} />
        </Modal>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    gap: spacing.sm,
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.sm,
    borderTopLeftRadius: radii.xl,
    borderTopRightRadius: radii.xl,
    borderWidth: 1,
    borderBottomWidth: 0,
    borderColor: colors.border,
    backgroundColor: colors.surface
  },
  hint: { textAlign: 'center', paddingVertical: spacing.sm },
  actions: { flexDirection: 'row', gap: spacing.sm },
  button: { flex: 1, paddingHorizontal: spacing.md }
});
