import { useCallback, useEffect, useRef, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { colors, radii, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import { errorText } from '../../../utils/errors';
import { applyLabel, ASK_NOTE, itemPath, partName, READING_LOST_MS, sharedNote, suggestedParts, type ReceiptItem, type ReceiptView } from '../receipt';
import { useJobsChanged } from '../../jobs/hooks/useJobsChanged';
import { useCanEdit } from '../../sharing/useCanEdit';
import { rupees, type CategoryPart } from '../split';

export interface ReceiptSplitProps {
  current: { categoryId?: string | null; categoryParts?: CategoryPart[] | null };
  nameOf: (id: string) => string | undefined;
  /** One part means the whole payment is that category. */
  onUse: (parts: CategoryPart[]) => void;
  /** Opens the category picker for one item. */
  onPick: (item: string, categoryId: string | null, picked: (categoryId: string) => void) => void;
}

/** The latest reading of a payment's receipts, followed while one is being read. */
function useReceipt(transactionId: string) {
  const [view, setView] = useState<ReceiptView | null>(null);
  const path = `transactions/${transactionId}/receipt`;

  const request = useRef(0);
  const load = useCallback(async () => {
    const id = ++request.current;
    try {
      const next = await apiClient.get<ReceiptView>(path);
      if (id === request.current) setView(next);
    } catch {
      // the receipt itself still shows; the next look may work
    }
  }, [path]);

  useJobsChanged(() => void load(), 'receiptVersion');

  const reading = view?.status === 'reading';
  useEffect(() => {
    if (!reading) return;
    const timer = setTimeout(() => void load(), READING_LOST_MS);
    return () => clearTimeout(timer);
  }, [reading, load]);

  const read = async () => {
    request.current++; // a look already on its way doesn't know about this
    setView({ status: 'reading' });
    try {
      setView(await apiClient.post<ReceiptView>(path, {}));
      void load(); // it may have been read before that answer came
    } catch (err) {
      setView({ status: 'failed', error: errorText(err, "The receipt couldn't be read. Try again.") });
    }
  };

  const [moveError, setMoveError] = useState('');
  const move = async (item: ReceiptItem, categoryId: string) => {
    setMoveError('');
    try {
      request.current++;
      setView(await apiClient.put<ReceiptView>(itemPath(transactionId, item), { name: item.name, categoryId }));
    } catch (err) {
      setMoveError(errorText(err, "The item couldn't be moved. Try again."));
      void load();
    }
  };
  return { view, read, move, moveError };
}

function Line({ name, amount, strong }: { name: string; amount: number; strong?: boolean }) {
  return (
    <View style={styles.line}>
      <AppText variant={strong ? undefined : 'caption'} tone={strong ? undefined : 'muted'} style={layout.grow}>
        {name}
      </AppText>
      <AppText variant={strong ? undefined : 'caption'} tone={strong ? undefined : 'muted'} style={styles.number}>
        {rupees(amount)}
      </AppText>
    </View>
  );
}

const Items = ({ items }: { items: ReceiptItem[] }) => (
  <>
    {items.map((item, index) => (
      <Line key={index} name={item.name} amount={item.amount} />
    ))}
  </>
);

/**
 * Reads the receipts attached to a payment and offers the split they suggest.
 * Nothing is saved here. One that came by email was read already (`canRead` off).
 */
export function ReceiptSplit({
  transactionId,
  canRead,
  current,
  nameOf,
  onUse,
  onPick
}: ReceiptSplitProps & { transactionId: string; canRead: boolean }) {
  const canEdit = useCanEdit();
  const { view, read, move, moveError } = useReceipt(transactionId);
  if (!view) return null;

  const suggestion = view.status === 'ready' ? view.suggestion : undefined;
  if (!suggestion) {
    if (!canEdit || !canRead) return null;
    const reading = view.status === 'reading';
    return (
      <View style={layout.gapXs}>
        <Button variant="secondary" size="sm" disabled={reading} onPress={() => void read()}>
          {reading ? 'Reading the receipt…' : 'Suggest a split'}
        </Button>
        {view.error ? <AppText variant="caption">{view.error}</AppText> : null}
      </View>
    );
  }

  const label = applyLabel(suggestion, current, nameOf);
  const note = sharedNote(suggestion);
  return (
    <View style={styles.card}>
      <View style={layout.rowSm}>
        <AppText weight="medium" numberOfLines={1} style={layout.grow}>
          {suggestion.shop || 'From the receipt'}
        </AppText>
        {canEdit && canRead ? (
          <Button variant="ghost" size="sm" onPress={() => void read()}>
            Read again
          </Button>
        ) : null}
      </View>
      {suggestion.problem ? (
        <View style={layout.gapXs}>
          <AppText variant="caption">{suggestion.problem}</AppText>
          <Items items={suggestion.items ?? []} />
        </View>
      ) : (
        <>
          {suggestion.parts.map((part) => (
            <View key={part.categoryId ?? 'none'} style={layout.gapXs}>
              <Line strong name={partName(part, nameOf)} amount={part.amount} />
              {!canEdit ? <Items items={part.items} /> : part.items.map((item) => (
                <Pressable
                  key={item.line}
                  accessibilityRole="button"
                  accessibilityLabel={`${item.name}, ${rupees(item.amount)}. Change category`}
                  style={({ pressed }) => [styles.item, pressed && styles.pressed]}
                  onPress={() => onPick(item.name, part.categoryId, (id) => void move(item, id))}
                >
                  <Line name={item.name} amount={item.amount} />
                  {item.ask ? <AppText variant="caption">{ASK_NOTE}</AppText> : null}
                </Pressable>
              ))}
            </View>
          ))}
          {note ? (
            <AppText variant="caption" tone="muted">
              {note}
            </AppText>
          ) : null}
          {moveError ? <AppText variant="caption">{moveError}</AppText> : null}
          {canEdit && label ? (
            <Button variant="secondary" size="sm" onPress={() => onUse(suggestedParts(suggestion))}>
              {label}
            </Button>
          ) : null}
        </>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: spacing.md,
    padding: spacing.lg,
    borderRadius: radii.lg,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border
  },
  item: {
    minHeight: 40,
    justifyContent: 'center'
  },
  pressed: {
    opacity: 0.6
  },
  line: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.lg
  },
  number: {
    fontVariant: ['tabular-nums']
  }
});
