import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { X } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { formatDayMonthYear } from '../../../utils/date';
import { EMPTY_FILTERS, type TransactionFilters } from '../filters';
import { useFilterNames, type ListKey } from '../hooks/useFilterLists';

/** One removable chip per applied value, under the search box. The review chips stand for `pendingOnly`. */
export function ActiveFilterChips({
  filters,
  onChange
}: {
  filters: TransactionFilters;
  onChange: (filters: TransactionFilters) => void;
}) {
  const names = useFilterNames();
  const chips: { key: string; kind: string; label: string; color?: string; remove: () => void }[] = [];
  const set = (patch: Partial<TransactionFilters>) => onChange({ ...filters, ...patch });

  if (filters.dateFrom) chips.push({ key: 'from', kind: 'From', label: formatDayMonthYear(filters.dateFrom), remove: () => set({ dateFrom: '' }) });
  if (filters.dateTo) chips.push({ key: 'to', kind: 'To', label: formatDayMonthYear(filters.dateTo), remove: () => set({ dateTo: '' }) });
  if (filters.note.trim()) chips.push({ key: 'note', kind: 'Note', label: `“${filters.note.trim()}”`, remove: () => set({ note: '' }) });
  const lists: { key: ListKey; kind: string }[] = [
    { key: 'accountIds', kind: 'Account' },
    { key: 'payeeIds', kind: 'Payee' },
    { key: 'categoryIds', kind: 'Category' },
    { key: 'tagIds', kind: 'Tag' }
  ];
  for (const { key, kind } of lists) {
    for (const id of filters[key]) {
      chips.push({
        key: `${key}-${id}`,
        kind,
        label: names[key].get(id) ?? `Unknown ${kind.toLowerCase()}`,
        color: key === 'tagIds' ? names.tagColors.get(id) : undefined,
        remove: () => set({ [key]: filters[key].filter((x) => x !== id) })
      });
    }
  }

  if (!chips.length) return null;

  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chips} style={styles.chipStrip}>
      {chips.map((chip) => (
        <View key={chip.key} style={styles.chip}>
          <AppText variant="caption" tone="faint">
            {chip.kind}
          </AppText>
          {chip.color ? <View style={[styles.dot, { backgroundColor: chip.color }]} /> : null}
          <AppText variant="caption" weight="medium" numberOfLines={1} style={layout.shrink}>
            {chip.label}
          </AppText>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={`Remove ${chip.kind.toLowerCase()} filter ${chip.label}`}
            hitSlop={8}
            onPress={chip.remove}
          >
            <X size={13} color={colors.muted} />
          </Pressable>
        </View>
      ))}
      {chips.length > 1 ? (
        <Pressable
          accessibilityRole="button"
          hitSlop={6}
          style={styles.clearAll}
          onPress={() => onChange({ ...EMPTY_FILTERS, pendingOnly: filters.pendingOnly })}
        >
          <AppText variant="caption" weight="semibold" tone="primary">
            Clear all
          </AppText>
        </Pressable>
      ) : null}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  chipStrip: {
    flexGrow: 0
  },
  chips: {
    gap: spacing.sm,
    alignItems: 'center'
  },
  chip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    maxWidth: 240,
    minHeight: 30,
    borderRadius: radii.full,
    backgroundColor: colors.surface,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.borderLight,
    paddingHorizontal: spacing.md
  },
  dot: {
    width: 7,
    height: 7,
    borderRadius: 4
  },
  clearAll: {
    paddingHorizontal: spacing.sm
  }
});
