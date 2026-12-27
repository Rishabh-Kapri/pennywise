import { useCanEdit } from '../../sharing/useCanEdit';
import { useState } from 'react';
import { Alert, Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { AmountSheetBody } from '../../../components/AmountKeypad';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { PickerOverlay } from '../../../components/Picker';
import { Segmented } from '../../../components/charts';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { formatDayMonth } from '../../../utils/date';
import { errorText } from '../../ai/llmSetup';
import type { RerunOptions } from '../hooks/useRerunOptions';
import { useReviewChoices } from '../hooks/useReviewChoices';
import { formatAgo } from '../jobText';
import { continueMessage, createFromReview, dismissMessage, rerunMessages, samePayment } from '../reviewApi';
import { REASON_LABELS, canContinueReview, prefill, reasonOf, toChoice, type ReviewForm } from '../reviewForm';
import { SOURCE_LABELS, formatMoney } from '../reviewList';
import type { InboundMessage, RerunInput } from '../types';
import { RerunOverlay } from './RerunOverlay';
import { FormRow, TextAction } from './ReviewParts';

type Overlay = 'payee' | 'category' | 'account' | 'amount' | 'date' | 'rerun' | null;

const DIRECTIONS = [
  { value: 'debit', label: 'Went out' },
  { value: 'credit', label: 'Came in' }
] as const;

/** Longer messages are folded: a bank email can run to a screenful. */
const TEXT_LINES = 7;
/** About what TEXT_LINES lines hold on a phone. */
const LONG_TEXT = 320;

interface ReviewSheetProps {
  message: InboundMessage;
  /** "2 of 7" while going through the list; empty when opened from Activity. */
  position: string;
  hasNext: boolean;
  options: RerunOptions;
  onClose: () => void;
  /** Leaves this one waiting and shows the next. */
  onSkip: () => void;
  /** It's on its way: off the list, on to the next. */
  onSettled: (message: InboundMessage) => void;
  /** An action was refused, so the list may be out of date. */
  onFailed: () => void;
}

/** One parked message: what it says, and what to do about it. */
export function ReviewSheet(props: ReviewSheetProps) {
  const [overlay, setOverlay] = useState<Overlay>(null);
  return (
    <Modal
      visible
      transparent
      statusBarTranslucent
      navigationBarTranslucent
      animationType="slide"
      onRequestClose={() => (overlay ? setOverlay(null) : props.onClose())}
    >
      {/* Remounted per run, so the next message starts from its own details without the sheet closing. */}
      <ReviewBody key={`${props.message.id}:${props.message.reportJobId}`} {...props} overlay={overlay} setOverlay={setOverlay} />
    </Modal>
  );
}

function ReviewBody({
  message,
  position,
  hasNext,
  options,
  onClose,
  onSkip,
  onSettled,
  onFailed,
  overlay,
  setOverlay
}: ReviewSheetProps & { overlay: Overlay; setOverlay: (overlay: Overlay) => void }) {
  const choices = useReviewChoices();
  const [form, setForm] = useState<ReviewForm>(() => prefill(message, choices.accounts, choices.categories));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [whole, setWhole] = useState(false);

  const review = message.review;
  const text = review?.text?.trim() ?? '';
  const long = text.length > LONG_TEXT || text.split('\n').length > TEXT_LINES;
  const canCreate = Boolean(review?.draft);
  const canEdit = useCanEdit();
  const canContinue = canContinueReview(review);
  const set = (patch: Partial<ReviewForm>) => {
    setForm((current) => ({ ...current, ...patch }));
    setError(null);
  };
  const pick = (patch: Partial<ReviewForm>) => {
    set(patch);
    setOverlay(null);
  };
  const unsure = (field: string) => review?.unsure?.includes(field) ?? false;
  const account = choices.accounts.find((a) => a.id === form.accountId);
  const category = choices.categories.find((c) => c.id === form.categoryId);
  const amount = Number(form.amount);

  const run = async (work: () => Promise<unknown>, failed: string) => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await work();
      setOverlay(null);
      onSettled(message);
    } catch (err) {
      setOverlay(null);
      setError(`${failed}: ${errorText(err, 'please try again.')}`);
      setBusy(false);
      onFailed();
    }
  };

  const create = () => {
    const choice = toChoice(form);
    if (typeof choice === 'string') {
      setError(choice);
      return;
    }
    void run(() => createFromReview(message, choice), "Couldn't create it");
  };

  const dismiss = () =>
    Alert.alert('Not a transaction?', "It leaves Review and won't come back here.", [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Not a transaction',
        style: 'destructive',
        onPress: () => void run(() => dismissMessage(message), "Couldn't dismiss it")
      }
    ]);

  const rerun = (choice: Omit<RerunInput, 'messageIds'>) =>
    void run(async () => {
      const result = await rerunMessages({ messageIds: [message.id], ...choice });
      if (result.queued === 0) throw new Error(result.skipped?.[0]?.reason ?? 'it was skipped.');
    }, "Couldn't run it again");

  return (
    <View style={StyleSheet.absoluteFill}>
      <SheetOverlay
        title={REASON_LABELS[reasonOf(message)]}
        subtitle={[position, SOURCE_LABELS[message.source], formatAgo(message.reportedAt)].filter(Boolean).join(' · ')}
        onClose={onClose}
        footer={canEdit ? (
          <View>
            {error ? (
              <AppText variant="caption" tone="danger" style={styles.error}>{error}</AppText>
            ) : null}
            {review?.reason === 'possible_duplicate' && review.duplicateOf ? (
              <Button
                style={styles.same}
                disabled={busy}
                onPress={() => void run(() => samePayment(message), "Couldn't link it")}
              >
                Same payment
              </Button>
            ) : null}
            <View style={styles.actions}>
              {canCreate ? (
                <Button variant={review?.duplicateOf ? 'secondary' : 'primary'} style={styles.main} disabled={busy} onPress={create}>
                  {busy ? 'Sending…' : hasNext ? 'Create and next' : 'Create'}
                </Button>
              ) : null}
              <Button
                variant={canCreate ? 'secondary' : 'primary'}
                style={canCreate ? styles.side : styles.main}
                disabled={busy}
                onPress={() => setOverlay('rerun')}
              >
                Run again
              </Button>
            </View>
            <View style={styles.actions}>
              {hasNext ? <TextAction disabled={busy} onPress={onSkip}>Skip</TextAction> : null}
              {canContinue ? (
                <TextAction disabled={busy} onPress={() => void run(() => continueMessage(message), "Couldn't continue it")}>
                  {review?.reason === 'possible_duplicate' ? 'Continue anyway' : 'Continue as read'}
                </TextAction>
              ) : null}
              <TextAction tone="danger" disabled={busy} onPress={dismiss}>Not a transaction</TextAction>
            </View>
          </View>
        ) : undefined}
      >
        <ScrollView contentContainerStyle={styles.body} showsVerticalScrollIndicator={false}>
          {text ? (
            <View style={styles.message}>
              <AppText variant="caption" selectable numberOfLines={long && !whole ? TEXT_LINES : undefined}>
                {text}
              </AppText>
              {long ? (
                <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setWhole(!whole)}>
                  <AppText variant="caption" tone="primary" weight="semibold">{whole ? 'Show less' : 'Show the whole message'}</AppText>
                </Pressable>
              ) : null}
            </View>
          ) : null}

          {message.reason ? <AppText variant="caption">{message.reason}</AppText> : null}
          {review?.suggestion?.reasoning ? (
            <AppText variant="caption" muted>The model said: {review.suggestion.reasoning}</AppText>
          ) : null}
          {review?.error ? <AppText variant="caption" tone="danger" selectable numberOfLines={4}>{review.error}</AppText> : null}

          {!canEdit ? null : canCreate ? (
            <View>
              <FormRow label="Payee" value={form.payeeName} unsure={unsure('merchant')} divider={false} onPress={() => setOverlay('payee')} />
              <FormRow label="Category" value={category?.name} onPress={() => setOverlay('category')} />
              <FormRow
                label="Account"
                value={account && `${account.name}${account.suffix ? ` ··${account.suffix}` : ''}`}
                unsure={unsure('account')}
                onPress={() => setOverlay('account')}
              />
              <FormRow
                label="Amount in INR"
                value={amount ? `${formatMoney(amount)} ${form.direction === 'credit' ? 'in' : 'out'}` : undefined}
                placeholder={form.requiresINR ? "Enter INR" : "Enter"}
                unsure={unsure('amount')}
                onPress={() => setOverlay('amount')}
              />
              <FormRow label="Date" value={formatDayMonth(form.date)} unsure={unsure('date')} onPress={() => setOverlay('date')} />
            </View>
          ) : (
            <AppText variant="caption" muted>
              Its details weren't read. Run it again, or add the transaction yourself and mark this as not a transaction.
            </AppText>
          )}
        </ScrollView>
      </SheetOverlay>

      {overlay === 'payee' ? (
        <PickerOverlay
          title="Payee"
          options={choices.payeeOptions}
          selectedId={form.payeeName}
          searchPlaceholder="Search or type a new payee"
          onSelect={(name) => pick({ payeeName: name ?? '' })}
          onCreate={(name) => pick({ payeeName: name })}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'category' ? (
        <PickerOverlay
          title="Category"
          options={choices.categoryOptions}
          selectedId={form.categoryId}
          onSelect={(id) => pick({ categoryId: id ?? '' })}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'account' ? (
        <PickerOverlay
          title="Account"
          options={choices.accountOptions}
          selectedId={form.accountId}
          onSelect={(id) => pick({ accountId: id ?? '' })}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'amount' ? (
        <SheetOverlay title="Amount" onClose={() => setOverlay(null)}>
          <View style={styles.amount}>
            <View style={styles.direction}>
              <Segmented options={DIRECTIONS} value={form.direction} onChange={(direction) => set({ direction })} />
            </View>
            <AmountSheetBody initialValue={amount || 0} onSave={(value) => pick({ amount: String(Math.abs(value)) })} />
          </View>
        </SheetOverlay>
      ) : null}
      {overlay === 'date' ? (
        <DatePickerOverlay value={form.date} onSelect={(date) => pick({ date })} onClose={() => setOverlay(null)} />
      ) : null}
      {overlay === 'rerun' ? (
        <RerunOverlay title="Run again" options={options} busy={busy} onRun={rerun} onClose={() => setOverlay(null)} />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  body: { gap: spacing.md },
  message: { gap: spacing.sm, padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.surfaceStrong },
  error: { paddingBottom: spacing.sm },
  actions: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  same: { marginBottom: spacing.sm },
  main: { flex: 1.5, paddingHorizontal: spacing.md },
  side: { flex: 1, paddingHorizontal: spacing.md },
  amount: { gap: spacing.md },
  direction: { alignItems: 'center' }
});
