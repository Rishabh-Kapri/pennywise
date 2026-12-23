import { useCallback, useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { colors, radii, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import { applyLabel, RECEIPT_POLL_MS, sharedNote, suggestedParts, type ReceiptItem, type ReceiptView } from '../receipt';
import { rupees, type CategoryPart } from '../split';

export interface ReceiptSplitProps {
  current: { categoryId?: string | null; categoryParts?: CategoryPart[] | null };
  nameOf: (id: string) => string | undefined;
  /** One part means the whole payment is that category. */
  onUse: (parts: CategoryPart[]) => void;
}

/** The latest reading of a payment's receipts, followed while one is being read. */
function useReceipt(transactionId: string) {
  const [view, setView] = useState<ReceiptView | null>(null);
  const path = `transactions/${transactionId}/receipt`;

  const load = useCallback(async () => {
    try {
      setView(await apiClient.get<ReceiptView>(path));
    } catch {
      // the receipt itself still shows; the next look may work
    }
  }, [path]);

  useEffect(() => {
    void load();
  }, [load]);

  const reading = view?.status === 'reading';
  useEffect(() => {
    if (!reading) return;
    const timer = setInterval(() => void load(), RECEIPT_POLL_MS);
    return () => clearInterval(timer);
  }, [reading, load]);

  const read = async () => {
    setView({ status: 'reading' });
    try {
      setView(await apiClient.post<ReceiptView>(path, {}));
    } catch (err) {
      setView({ status: 'failed', error: err instanceof Error ? err.message : "The receipt couldn't be read. Try again." });
    }
  };
  return { view, read };
}

function Line({ name, amount, strong }: { name: string; amount: number; strong?: boolean }) {
  return (
    <View style={styles.line}>
      <AppText variant={strong ? undefined : 'caption'} tone={strong ? undefined : 'muted'} style={styles.name}>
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

/** Reads the receipts attached to a payment and offers the split they suggest. Nothing is saved here. */
export function ReceiptSplit({ transactionId, current, nameOf, onUse }: ReceiptSplitProps & { transactionId: string }) {
  const { view, read } = useReceipt(transactionId);
  if (!view) return null;

  const suggestion = view.status === 'ready' ? view.suggestion : undefined;
  if (!suggestion) {
    const reading = view.status === 'reading';
    return (
      <View style={styles.group}>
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
      <View style={styles.header}>
        <AppText weight="medium" numberOfLines={1} style={styles.name}>
          {suggestion.shop || 'From the receipt'}
        </AppText>
        <Button variant="ghost" size="sm" onPress={() => void read()}>
          Read again
        </Button>
      </View>
      {suggestion.problem ? (
        <View style={styles.group}>
          <AppText variant="caption">{suggestion.problem}</AppText>
          <Items items={suggestion.items ?? []} />
        </View>
      ) : (
        <>
          {suggestion.parts.map((part) => (
            <View key={part.categoryId ?? 'none'} style={styles.group}>
              <Line
                strong
                name={part.categoryId ? (nameOf(part.categoryId) ?? 'Category') : 'No matching category'}
                amount={part.amount}
              />
              <Items items={part.items} />
            </View>
          ))}
          {note ? (
            <AppText variant="caption" tone="muted">
              {note}
            </AppText>
          ) : null}
          {label ? (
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
  group: {
    gap: spacing.xs
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  },
  line: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.lg
  },
  name: {
    flex: 1,
    minWidth: 0
  },
  number: {
    fontVariant: ['tabular-nums']
  }
});
