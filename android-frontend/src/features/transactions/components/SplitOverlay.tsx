import { useEffect, useState, type RefObject } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { Plus, X } from 'lucide-react-native';
import { AmountSheetBody } from '../../../components/AmountKeypad';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { PickerOverlay, type PickerOption } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { money } from '../../budget/historyDisplay';
import { removePart, setPartAmount, splitProblem, unassigned, type CategoryPart } from '../split';

/** Divides one payment over several categories. Goes inside the transaction editor's Modal. */
export function SplitOverlay({
  total,
  initialParts,
  options,
  canRemove,
  back,
  onSave,
  onClose
}: {
  total: number;
  initialParts: CategoryPart[];
  options: PickerOption[];
  /** The payment is already split, so the split can be taken off. */
  canRemove: boolean;
  /** Set while a picker or keypad is up: the Back button closes that, not the split. */
  back: RefObject<(() => void) | null>;
  /** One part or none means it's no longer split. */
  onSave: (parts: CategoryPart[]) => void;
  onClose: () => void;
}) {
  const [parts, setParts] = useState(() => initialParts.map((part) => ({ ...part, amount: Math.abs(part.amount) })));
  const [editing, setEditing] = useState<{ row: number; field: 'category' | 'amount' } | null>(null);
  const nameOf = (id: string) => options.find((option) => option.id === id)?.label;
  const problem = splitProblem(total, parts);
  const close = () => setEditing(null);
  useEffect(() => {
    back.current = editing ? () => setEditing(null) : null;
    return () => {
      back.current = null;
    };
  }, [back, editing]);

  if (editing?.field === 'category') {
    const taken = parts.filter((_, i) => i !== editing.row).map((part) => part.categoryId);
    return (
      <PickerOverlay
        title="Category"
        options={options.filter((option) => !taken.includes(option.id))}
        selectedId={parts[editing.row].categoryId}
        searchPlaceholder="Search categories"
        onSelect={(id) => {
          if (id) setParts(parts.map((part, i) => (i === editing.row ? { ...part, categoryId: id } : part)));
          close();
        }}
        onClose={close}
      />
    );
  }

  if (editing) {
    const part = parts[editing.row];
    return (
      <SheetOverlay title={nameOf(part.categoryId) ?? `Part ${editing.row + 1}`} subtitle={`Of ${money(total)}`} onClose={close}>
        <AmountSheetBody
          initialValue={part.amount}
          onSave={(value) => {
            setParts(setPartAmount(total, parts, editing.row, Math.abs(value)));
            close();
          }}
        />
      </SheetOverlay>
    );
  }

  return (
    <SheetOverlay
      title="Split over categories"
      subtitle={money(total)}
      onClose={onClose}
      footer={
        <View style={styles.footer}>
          {problem ? (
            <AppText variant="caption" tone={unassigned(total, parts) ? 'danger' : 'muted'}>
              {problem}
            </AppText>
          ) : null}
          <View style={styles.actions}>
            {canRemove ? (
              <Button variant="secondary" style={styles.action} onPress={() => onSave([])}>
                Remove split
              </Button>
            ) : null}
            <Button style={styles.action} disabled={Boolean(problem)} onPress={() => onSave(parts)}>
              Done
            </Button>
          </View>
        </View>
      }
    >
      <ScrollView contentContainerStyle={styles.list} showsVerticalScrollIndicator={false}>
        {parts.map((part, row) => {
          const name = nameOf(part.categoryId);
          return (
            <View key={row} style={styles.part}>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`Category: ${name ?? 'Choose a category'}`}
                style={({ pressed }) => [styles.box, styles.name, pressed && styles.pressed]}
                onPress={() => setEditing({ row, field: 'category' })}
              >
                <AppText numberOfLines={1} tone={name ? undefined : 'faint'}>
                  {name ?? 'Choose a category'}
                </AppText>
              </Pressable>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`Amount for ${name ?? `part ${row + 1}`}: ${money(part.amount)}`}
                style={({ pressed }) => [styles.box, styles.amount, pressed && styles.pressed]}
                onPress={() => setEditing({ row, field: 'amount' })}
              >
                <AppText tabular numberOfLines={1} adjustsFontSizeToFit tone={part.amount ? undefined : 'faint'}>
                  {money(part.amount)}
                </AppText>
              </Pressable>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`Remove ${name ?? `part ${row + 1}`}`}
                hitSlop={8}
                disabled={parts.length < 3}
                style={({ pressed }) => [styles.remove, parts.length < 3 && styles.hidden, pressed && styles.pressed]}
                onPress={() => setParts(removePart(total, parts, row))}
              >
                <X size={18} color={colors.muted} />
              </Pressable>
            </View>
          );
        })}
        <Pressable
          accessibilityRole="button"
          style={({ pressed }) => [styles.add, pressed && styles.pressed]}
          onPress={() => setParts([...parts, { categoryId: '', amount: Math.max(0, unassigned(total, parts)) }])}
        >
          <Plus size={16} color={colors.primary} />
          <AppText weight="medium" tone="primary">
            Add category
          </AppText>
        </Pressable>
      </ScrollView>
    </SheetOverlay>
  );
}

const styles = StyleSheet.create({
  list: {
    gap: spacing.sm
  },
  part: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  },
  box: {
    minHeight: 48,
    justifyContent: 'center',
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md
  },
  name: {
    flex: 1,
    minWidth: 0
  },
  amount: {
    width: 120,
    alignItems: 'flex-end'
  },
  remove: {
    width: 28,
    height: 48,
    alignItems: 'center',
    justifyContent: 'center'
  },
  // two parts can't lose one and stay a split; "Remove split" does that
  hidden: {
    display: 'none'
  },
  add: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 44
  },
  footer: {
    gap: spacing.sm
  },
  actions: {
    flexDirection: 'row',
    gap: spacing.sm
  },
  action: {
    flex: 1
  },
  pressed: {
    opacity: 0.7
  }
});
