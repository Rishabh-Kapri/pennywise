import { useMemo, useState, type ReactNode } from 'react';
import { Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { ChevronRight, X } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { SwitchRow, TextField } from '../../../components/Form';
import { PickerOverlay, type PickerOption } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { formatDayMonthYear, todayKey } from '../../../utils/date';
import { usePickerOptions } from '../usePickerOptions';
import { EMPTY_FILTERS, hasActiveFilters, type TransactionFilters } from '../filters';

type ListKey = 'accountIds' | 'payeeIds' | 'categoryIds' | 'tagIds';
type Overlay = ListKey | 'dateFrom' | 'dateTo' | null;

/** Names for filter ids, from the store; closed accounts and hidden categories included. */
export function useFilterNames() {
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const tags = useAppSelector((state) => state.tags.tags);

  return useMemo(() => {
    const index = (list: { id?: string; name: string }[]) =>
      new Map(list.filter((item) => item.id).map((item) => [item.id as string, item.name]));
    return {
      accountIds: index(accounts),
      payeeIds: index(payees),
      categoryIds: index(groups.flatMap((group) => group.categories)),
      tagIds: index(tags),
      tagColors: new Map(tags.filter((tag) => tag.id).map((tag) => [tag.id as string, tag.color]))
    };
  }, [accounts, payees, groups, tags]);
}

function FilterRow({
  label,
  value,
  placeholder,
  onPress,
  onClear
}: {
  label: string;
  value: string;
  placeholder: string;
  onPress: () => void;
  onClear?: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${label}: ${value || placeholder}`}
      style={({ pressed }) => [styles.row, pressed && styles.pressed]}
      onPress={onPress}
    >
      <View style={styles.rowText}>
        <AppText variant="label" tone="faint">
          {label}
        </AppText>
        <AppText numberOfLines={1} style={value ? undefined : styles.placeholder}>
          {value || placeholder}
        </AppText>
      </View>
      {value && onClear ? (
        <Pressable accessibilityLabel={`Clear ${label.toLowerCase()}`} hitSlop={10} onPress={onClear}>
          <X size={16} color={colors.faint} />
        </Pressable>
      ) : (
        <ChevronRight size={16} color={colors.faint} />
      )}
    </Pressable>
  );
}

/**
 * The web's filter panel as a sheet: note, date range, accounts, payees,
 * categories, tags and pending-only. Edits a copy; Apply hands it back.
 */
export function TransactionFilterSheet({
  filters: initial,
  hideAccounts,
  onApply,
  onClose
}: {
  filters: TransactionFilters;
  /** an account's own list doesn't filter by account */
  hideAccounts?: boolean;
  onApply: (filters: TransactionFilters) => void;
  onClose: () => void;
}) {
  const [filters, setFilters] = useState(initial);
  const [overlay, setOverlay] = useState<Overlay>(null);
  const names = useFilterNames();
  const { payeeOptions, categoryOptions } = usePickerOptions();
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const tags = useAppSelector((state) => state.tags.tags);

  // closed accounts too: their history is still worth finding
  const accountOptions: PickerOption[] = useMemo(
    () =>
      accounts
        .filter((account) => account.id && !account.deleted)
        .map((account) => ({
          id: account.id as string,
          label: account.name,
          sublabel: account.suffix ? `••${account.suffix}` : undefined,
          group: account.closed ? 'Closed' : 'Open'
        }))
        .sort((a, b) => (a.group === b.group ? 0 : a.group === 'Open' ? -1 : 1)),
    [accounts]
  );
  const tagOptions: PickerOption[] = useMemo(
    () => tags.filter((tag) => tag.id).map((tag) => ({ id: tag.id as string, label: tag.name, color: tag.color })),
    [tags]
  );

  const set = (patch: Partial<TransactionFilters>) => setFilters((current) => ({ ...current, ...patch }));
  const toggle = (key: ListKey, id: string | null) =>
    setFilters((current) => {
      if (id === null) return { ...current, [key]: [] };
      const list = current[key];
      return { ...current, [key]: list.includes(id) ? list.filter((x) => x !== id) : [...list, id] };
    });
  const summary = (key: ListKey) =>
    filters[key].map((id) => names[key].get(id) ?? 'Unknown').join(', ');

  const lists: { key: ListKey; label: string; placeholder: string; options: PickerOption[] }[] = [
    ...(hideAccounts ? [] : [{ key: 'accountIds' as const, label: 'Accounts', placeholder: 'Any account', options: accountOptions }]),
    { key: 'payeeIds', label: 'Payees', placeholder: 'Any payee', options: payeeOptions },
    { key: 'categoryIds', label: 'Categories', placeholder: 'Any category', options: categoryOptions },
    { key: 'tagIds', label: 'Tags', placeholder: 'Any tag', options: tagOptions }
  ];
  const openList = lists.find((list) => list.key === overlay);

  let pickers: ReactNode = null;
  if (openList) {
    pickers = (
      <PickerOverlay
        title={openList.label}
        options={openList.options}
        selectedIds={filters[openList.key]}
        clearLabel={openList.placeholder}
        onSelect={(id) => toggle(openList.key, id)}
        onClose={() => setOverlay(null)}
      />
    );
  } else if (overlay === 'dateFrom' || overlay === 'dateTo') {
    pickers = (
      <DatePickerOverlay
        title={overlay === 'dateFrom' ? 'From' : 'To'}
        value={filters[overlay] || todayKey()}
        onSelect={(date) => {
          set({ [overlay]: date });
          setOverlay(null);
        }}
        onClose={() => setOverlay(null)}
      />
    );
  }

  const rangeWrong = Boolean(filters.dateFrom && filters.dateTo && filters.dateFrom > filters.dateTo);

  return (
    <Modal visible transparent statusBarTranslucent navigationBarTranslucent animationType="slide" onRequestClose={onClose}>
      <SheetOverlay
        title="Filters"
        onClose={onClose}
        size="tall"
        headerRight={
          hasActiveFilters(filters) ? (
            <Pressable
              accessibilityRole="button"
              hitSlop={8}
              onPress={() => setFilters(hideAccounts ? { ...EMPTY_FILTERS, accountIds: filters.accountIds } : EMPTY_FILTERS)}
            >
              <AppText variant="caption" weight="semibold" tone="primary">
                Clear all
              </AppText>
            </Pressable>
          ) : null
        }
        footer={
          <Button disabled={rangeWrong} onPress={() => onApply({ ...filters, note: filters.note.trim() })}>
            Show transactions
          </Button>
        }
      >
        <ScrollView contentContainerStyle={styles.body} keyboardShouldPersistTaps="handled" showsVerticalScrollIndicator={false}>
          <TextField
            label="Note contains"
            value={filters.note}
            placeholder="Any note"
            onChangeText={(note) => set({ note })}
            returnKeyType="done"
          />

          <View style={styles.group}>
            <FilterRow
              label="From"
              value={filters.dateFrom ? formatDayMonthYear(filters.dateFrom) : ''}
              placeholder="Any date"
              onPress={() => setOverlay('dateFrom')}
              onClear={() => set({ dateFrom: '' })}
            />
            <View style={styles.divider} />
            <FilterRow
              label="To"
              value={filters.dateTo ? formatDayMonthYear(filters.dateTo) : ''}
              placeholder="Any date"
              onPress={() => setOverlay('dateTo')}
              onClear={() => set({ dateTo: '' })}
            />
          </View>
          {rangeWrong ? (
            <AppText variant="caption" tone="danger">
              From is after To.
            </AppText>
          ) : null}

          <View style={styles.group}>
            {lists.map((list, index) => (
              <View key={list.key}>
                {index ? <View style={styles.divider} /> : null}
                <FilterRow
                  label={list.label}
                  value={summary(list.key)}
                  placeholder={list.placeholder}
                  onPress={() => setOverlay(list.key)}
                  onClear={() => set({ [list.key]: [] })}
                />
              </View>
            ))}
          </View>

          <View style={styles.group}>
            <SwitchRow
              title="Pending approval only"
              detail="Imported transactions you haven't approved yet"
              value={filters.pendingOnly}
              onChange={(pendingOnly) => set({ pendingOnly })}
            />
          </View>
        </ScrollView>
      </SheetOverlay>
      {pickers}
    </Modal>
  );
}

/** One removable chip per applied value, under the search box. */
export function ActiveFilterChips({
  filters,
  onChange,
  hideAccounts
}: {
  filters: TransactionFilters;
  onChange: (filters: TransactionFilters) => void;
  hideAccounts?: boolean;
}) {
  const names = useFilterNames();
  const chips: { key: string; kind: string; label: string; color?: string; remove: () => void }[] = [];
  const set = (patch: Partial<TransactionFilters>) => onChange({ ...filters, ...patch });

  if (filters.dateFrom) chips.push({ key: 'from', kind: 'From', label: formatDayMonthYear(filters.dateFrom), remove: () => set({ dateFrom: '' }) });
  if (filters.dateTo) chips.push({ key: 'to', kind: 'To', label: formatDayMonthYear(filters.dateTo), remove: () => set({ dateTo: '' }) });
  if (filters.note.trim()) chips.push({ key: 'note', kind: 'Note', label: `“${filters.note.trim()}”`, remove: () => set({ note: '' }) });
  const lists: { key: ListKey; kind: string }[] = [
    ...(hideAccounts ? [] : [{ key: 'accountIds' as const, kind: 'Account' }]),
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
  if (filters.pendingOnly) chips.push({ key: 'pending', kind: 'Status', label: 'Pending approval', remove: () => set({ pendingOnly: false }) });

  if (!chips.length) return null;

  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chips} style={styles.chipStrip}>
      {chips.map((chip) => (
        <View key={chip.key} style={styles.chip}>
          <AppText variant="caption" tone="faint">
            {chip.kind}
          </AppText>
          {chip.color ? <View style={[styles.dot, { backgroundColor: chip.color }]} /> : null}
          <AppText variant="caption" weight="medium" numberOfLines={1} style={styles.chipLabel}>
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
          onPress={() => onChange(hideAccounts ? { ...EMPTY_FILTERS, accountIds: filters.accountIds } : EMPTY_FILTERS)}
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
  body: {
    gap: spacing.lg,
    paddingBottom: spacing.lg
  },
  group: {
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    minHeight: 56,
    paddingVertical: spacing.sm
  },
  rowText: {
    flex: 1,
    minWidth: 0,
    gap: 2
  },
  placeholder: {
    color: colors.faint
  },
  divider: {
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.border
  },
  pressed: {
    opacity: 0.7
  },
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
  chipLabel: {
    flexShrink: 1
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
