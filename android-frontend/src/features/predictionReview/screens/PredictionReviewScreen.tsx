import { useEffect, useState } from 'react';
import { Modal, RefreshControl, StyleSheet, View } from 'react-native';
import { Bot, ListChecks } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { ErrorNote, PillButton, SwitchRow } from '../../../components/Form';
import { PickerField, PickerOverlay } from '../../../components/Picker';
import { Screen } from '../../../components/Screen';
import { SheetOverlay } from '../../../components/Sheet';
import { StackHeader } from '../../../components/StackHeader';
import { colors, radii, spacing } from '../../../theme';
import { LoadingState } from '../../../utils/constants';
import { formatCurrency, formatShortDate } from '../../../utils/date';
import { formatConfidence } from '../../ai/utils';
import { askAboutPayment } from '../../memory/paymentQuestion';
import { usePickerOptions } from '../../transactions/usePickerOptions';
import {
  fetchReviewQueue,
  reviewPrediction,
  selectReviewError,
  selectReviewIncludeReviewed,
  selectReviewItems,
  selectReviewLoading,
  selectReviewSubmittingId,
  setIncludeReviewed
} from '../store/predictionReviewSlice';
import type { PredictionReviewItem } from '../types';

/** Same buckets as the web's confidenceLevel (utils/format.ts). */
function confidenceTone(value?: number | null): { bg: string; fg: string } {
  if (value === null || value === undefined) return { bg: colors.surfaceStrong, fg: colors.muted };
  const percent = value <= 1 ? value * 100 : value;
  if (percent >= 80) return { bg: colors.successMuted, fg: colors.success };
  if (percent >= 50) return { bg: colors.warningMuted, fg: colors.warning };
  return { bg: colors.dangerMuted, fg: colors.danger };
}

function Chip({ label, value }: { label: string; value?: number | null }) {
  const tone = confidenceTone(value);
  return (
    <View style={[styles.chip, { backgroundColor: tone.bg }]}>
      <AppText variant="caption" weight="semibold" style={{ color: tone.fg }}>
        {label} {formatConfidence(value)}
      </AppText>
    </View>
  );
}

function ValueLine({ label, value }: { label: string; value?: string | null }) {
  return (
    <View style={styles.valueLine}>
      <AppText variant="caption" tone="faint">
        {label}
      </AppText>
      <AppText variant="caption" weight="medium" numberOfLines={1} muted={!value}>
        {value || '—'}
      </AppText>
    </View>
  );
}

type Overlay = 'payee' | 'category' | null;

/** Pick a new payee and/or category; only what changed is sent. */
function CorrectSheet({ item, onClose }: { item: PredictionReviewItem; onClose: () => void }) {
  const dispatch = useAppDispatch();
  const submittingId = useAppSelector(selectReviewSubmittingId);
  const { payeeOptions, categoryOptions } = usePickerOptions();
  const [payeeId, setPayeeId] = useState<string | null>(item.currentPayeeId ?? null);
  const [categoryId, setCategoryId] = useState<string | null>(item.currentCategoryId ?? null);
  const [overlay, setOverlay] = useState<Overlay>(null);

  const changedPayee = payeeId && payeeId !== item.currentPayeeId ? payeeId : undefined;
  const changedCategory = categoryId && categoryId !== item.currentCategoryId ? categoryId : undefined;
  const nameOf = (options: { id: string; label: string }[], id: string | null) =>
    options.find((option) => option.id === id)?.label;

  const save = async () => {
    // the API rejects an empty correction
    if (!changedPayee && !changedCategory) {
      onClose();
      return;
    }
    const saved = await dispatch(
      reviewPrediction({ id: item.id, request: { action: 'correct', payeeId: changedPayee, categoryId: changedCategory } })
    );
    onClose();
    if (reviewPrediction.fulfilled.match(saved)) void askAboutPayment(item.transactionId, item.budgetId);
  };

  return (
    <Modal visible transparent statusBarTranslucent navigationBarTranslucent animationType="slide" onRequestClose={onClose}>
      <SheetOverlay
        title="Correct prediction"
        subtitle={`${formatShortDate(item.transactionDate)} · ${formatCurrency(item.transactionAmount, { signed: true })}`}
        onClose={onClose}
        footer={
          <Button disabled={submittingId === item.id} onPress={() => void save()}>
            Save
          </Button>
        }
      >
        <View style={styles.sheetBody}>
          <PickerField
            label="Payee"
            value={nameOf(payeeOptions, payeeId) ?? item.currentPayeeName}
            placeholder="Choose payee"
            onPress={() => setOverlay('payee')}
          />
          <PickerField
            label="Category"
            value={nameOf(categoryOptions, categoryId) ?? item.currentCategoryName}
            placeholder="Uncategorized"
            onPress={() => setOverlay('category')}
          />
          <AppText variant="caption" muted>
            Corrections update the transaction and teach Pennywise.
          </AppText>
        </View>
      </SheetOverlay>
      {overlay === 'payee' ? (
        <PickerOverlay
          title="Payee"
          options={payeeOptions}
          selectedId={payeeId}
          searchPlaceholder="Search payees"
          onSelect={(id) => {
            if (id) setPayeeId(id);
            setOverlay(null);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'category' ? (
        <PickerOverlay
          title="Category"
          options={categoryOptions}
          selectedId={categoryId}
          searchPlaceholder="Search categories"
          onSelect={(id) => {
            if (id) setCategoryId(id);
            setOverlay(null);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
    </Modal>
  );
}

function ReviewCard({ item, onCorrect }: { item: PredictionReviewItem; onCorrect: () => void }) {
  const dispatch = useAppDispatch();
  const submitting = useAppSelector(selectReviewSubmittingId) === item.id;

  return (
    <Card style={[styles.card, item.reviewedAt ? styles.reviewed : null]}>
      <View style={styles.cardHead}>
        <View style={styles.grow}>
          <AppText weight="semibold" tabular tone={item.transactionAmount > 0 ? 'success' : undefined}>
            {formatCurrency(item.transactionAmount, { signed: true })}
          </AppText>
          <AppText variant="caption" muted numberOfLines={1}>
            {[formatShortDate(item.transactionDate), item.accountName].filter(Boolean).join(' · ')}
          </AppText>
        </View>
        {item.reviewedAt ? (
          <View style={[styles.chip, styles.reviewedChip]}>
            <AppText variant="caption" weight="semibold" tone="success">
              Reviewed
            </AppText>
          </View>
        ) : null}
      </View>

      <View style={styles.chips}>
        <Chip label="payee" value={item.payeeConfidence} />
        <Chip label="category" value={item.categoryConfidence} />
        <View style={[styles.chip, styles.sourceChip]}>
          <AppText variant="caption" muted>
            {item.source}
          </AppText>
        </View>
      </View>

      <View style={styles.comparison}>
        <View style={styles.column}>
          <View style={styles.columnTitle}>
            <Bot size={13} color={colors.muted} />
            <AppText variant="label" tone="faint">
              Predicted
            </AppText>
          </View>
          <ValueLine label="Payee" value={item.predictedPayeeName ?? item.extractedPayee} />
          <ValueLine label="Category" value={item.predictedCategoryName} />
        </View>
        <View style={styles.column}>
          <AppText variant="label" tone="faint">
            On transaction
          </AppText>
          <ValueLine label="Payee" value={item.currentPayeeName} />
          <ValueLine label="Category" value={item.currentCategoryName} />
        </View>
      </View>

      {item.transactionNote ? (
        <AppText variant="caption" muted numberOfLines={3} style={styles.note}>
          {item.transactionNote}
        </AppText>
      ) : null}

      <View style={styles.actions}>
        <PillButton label="Correct" disabled={submitting} onPress={onCorrect} />
        <PillButton
          label={submitting ? 'Saving…' : 'Looks right'}
          tone="primary"
          disabled={submitting}
          onPress={() => void dispatch(reviewPrediction({ id: item.id, request: { action: 'accept' } }))}
        />
      </View>
    </Card>
  );
}

/** Settings → Prediction Review: confirm or correct transactions the AI classified. */
export function PredictionReviewScreen() {
  const dispatch = useAppDispatch();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const items = useAppSelector(selectReviewItems);
  const loading = useAppSelector(selectReviewLoading);
  const includeReviewed = useAppSelector(selectReviewIncludeReviewed);
  const error = useAppSelector(selectReviewError);
  const [correcting, setCorrecting] = useState<PredictionReviewItem | null>(null);
  const [refreshing, setRefreshing] = useState(false);

  // Reload on open, on budget switch and when "Show reviewed" flips (which resets loading to idle).
  useEffect(() => {
    if (budgetId) void dispatch(fetchReviewQueue(includeReviewed));
  }, [dispatch, budgetId, includeReviewed]);

  const refresh = async () => {
    setRefreshing(true);
    await dispatch(fetchReviewQueue(includeReviewed));
    setRefreshing(false);
  };

  const pendingCount = items.filter((item) => !item.reviewedAt).length;

  return (
    <Screen
      style={styles.screen}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
    >
      <StackHeader title="Prediction review" subtitle="Pennywise learns from what you correct" />

      <Card>
        <SwitchRow
          title="Show reviewed"
          detail={
            includeReviewed
              ? `${items.length} prediction${items.length === 1 ? '' : 's'} · ${pendingCount} pending`
              : `${items.length} awaiting review · least confident first`
          }
          value={includeReviewed}
          onChange={(value) => dispatch(setIncludeReviewed(value))}
        />
      </Card>

      {error ? <ErrorNote>{error}</ErrorNote> : null}

      {loading === LoadingState.PENDING && items.length === 0 ? (
        <Card>
          <AppText variant="caption" muted>
            Loading…
          </AppText>
        </Card>
      ) : items.length === 0 ? (
        <EmptyState
          icon={<ListChecks size={24} color={colors.primary} />}
          title="Nothing to review"
          body="Every prediction has been triaged."
        />
      ) : (
        items.map((item) => <ReviewCard key={item.id} item={item} onCorrect={() => setCorrecting(item)} />)
      )}

      {correcting ? <CorrectSheet key={correcting.id} item={correcting} onClose={() => setCorrecting(null)} /> : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: {
    gap: spacing.lg
  },
  grow: {
    flex: 1,
    minWidth: 0
  },
  card: {
    gap: spacing.md
  },
  reviewed: {
    opacity: 0.7
  },
  cardHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  chips: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.xs
  },
  chip: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: radii.full
  },
  sourceChip: {
    backgroundColor: colors.surfaceStrong
  },
  reviewedChip: {
    backgroundColor: colors.successMuted
  },
  comparison: {
    flexDirection: 'row',
    gap: spacing.md
  },
  column: {
    flex: 1,
    minWidth: 0,
    gap: spacing.xs,
    padding: spacing.sm,
    borderRadius: radii.sm,
    backgroundColor: colors.surfaceStrong
  },
  columnTitle: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs
  },
  valueLine: {
    gap: 0
  },
  note: {
    fontStyle: 'italic'
  },
  actions: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: spacing.sm
  },
  sheetBody: {
    gap: spacing.lg,
    paddingBottom: spacing.md
  }
});
