import type { ReactNode } from 'react';
import { Pressable, StyleSheet, TextInput, View } from 'react-native';
import { CalendarDays, ChevronRight, FolderOpen, NotebookPen, Store, WalletCards } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { formatRelativeDay } from '../../../utils/date';
import type { TxnDraft } from '../transactionDraft';
import type { DraftOptions } from '../hooks/useDraftOptions';
import type { DraftSplit } from '../hooks/useDraftSplit';
import { categoryLabel } from '../split';
import type { Overlay } from './EditorPickers';

/** One tappable line of the form: icon, label, current value. */
function FieldRow({
  icon,
  label,
  value,
  placeholder,
  onPress,
  warn,
  action
}: {
  icon: ReactNode;
  label: string;
  value?: string | null;
  placeholder: string;
  onPress: () => void;
  warn?: boolean;
  /** A second thing to do with the field, beside its arrow. */
  action?: { label: string; onPress: () => void };
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${label}: ${value || placeholder}`}
      style={({ pressed }) => [styles.fieldRow, pressed && layout.tintStrong]}
      onPress={onPress}
    >
      <View style={styles.fieldIcon}>{icon}</View>
      <View style={layout.grow}>
        <AppText variant="caption" tone="faint">
          {label}
        </AppText>
        <AppText
          numberOfLines={1}
          weight={value ? 'medium' : 'regular'}
          style={!value && (warn ? layout.textWarning : layout.textFaint)}
        >
          {value || placeholder}
        </AppText>
      </View>
      {action ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={`${action.label} ${label.toLowerCase()}`}
          hitSlop={10}
          style={({ pressed }) => [styles.fieldAction, pressed && layout.pressed]}
          onPress={action.onPress}
        >
          <AppText variant="caption" weight="semibold" tone="primary">
            {action.label}
          </AppText>
        </Pressable>
      ) : null}
      <ChevronRight size={18} color={colors.faint} />
    </Pressable>
  );
}

export function EditorFields({
  draft,
  options,
  split,
  onOpen,
  onNote,
  onNoteFocus
}: {
  draft: TxnDraft;
  options: DraftOptions;
  split: DraftSplit;
  onOpen: (overlay: Overlay) => void;
  onNote: (note: string) => void;
  onNoteFocus: () => void;
}) {
  const { accountName, payeeName, categoryName, isTransfer } = options;
  return (
    <View style={styles.fieldGroup}>
      <FieldRow
        icon={<Store size={18} color={colors.text} />}
        label="Payee"
        value={payeeName}
        placeholder="Choose payee"
        warn
        onPress={() => onOpen('payee')}
      />
      <View style={styles.divider} />
      <FieldRow
        icon={<FolderOpen size={18} color={colors.text} />}
        label="Category"
        value={isTransfer && !draft.categoryId ? 'Transfer' : categoryLabel(categoryName, draft.categoryParts)}
        placeholder="Uncategorized"
        onPress={() => onOpen(split.active ? 'split' : 'category')}
        action={split.canSplit && !split.active ? { label: 'Split', onPress: () => onOpen('split') } : undefined}
      />
      <View style={styles.divider} />
      <FieldRow
        icon={<WalletCards size={18} color={colors.text} />}
        label="Account"
        value={accountName}
        placeholder="Choose account"
        warn
        onPress={() => onOpen('account')}
      />
      <View style={styles.divider} />
      <FieldRow
        icon={<CalendarDays size={18} color={colors.text} />}
        label="Date"
        value={formatRelativeDay(draft.date)}
        placeholder="Pick a date"
        onPress={() => onOpen('date')}
      />
      <View style={styles.divider} />
      <View style={styles.fieldRow}>
        <View style={styles.fieldIcon}>
          <NotebookPen size={18} color={colors.text} />
        </View>
        <TextInput
          value={draft.note}
          onChangeText={onNote}
          onFocus={onNoteFocus}
          style={styles.noteInput}
          placeholder="Add a memo"
          placeholderTextColor={colors.faint}
          multiline
        />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  fieldGroup: {
    borderRadius: radii.lg,
    borderWidth: 1,
    borderColor: colors.border,
    overflow: 'hidden'
  },
  fieldRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    minHeight: 54,
    paddingHorizontal: 12,
    paddingVertical: 6
  },
  fieldIcon: {
    width: 36,
    height: 36,
    borderRadius: 11,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  fieldAction: {
    minHeight: 32,
    justifyContent: 'center',
    borderRadius: radii.full,
    backgroundColor: colors.primaryMuted,
    paddingHorizontal: spacing.md
  },
  divider: {
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.border,
    marginLeft: 12 + 36 + spacing.md
  },
  noteInput: {
    flex: 1,
    color: colors.text,
    fontSize: 15,
    paddingVertical: spacing.sm
  }
});
