import { useState } from 'react';
import { Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { ChevronRight, X } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { SwitchRow, TextField } from '../../../components/Form';
import { PickerOverlay } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { formatDayMonthYear, todayKey } from '../../../utils/date';
import { EMPTY_FILTERS, hasActiveFilters, type TransactionFilters } from '../filters';
import { useFilterLists, useFilterNames, type ListKey } from '../hooks/useFilterLists';

const DATES = [
  { key: 'dateFrom', label: 'From', placeholder: 'Any date' },
  { key: 'dateTo', label: 'To', placeholder: 'Any date' }
] as const;

type RowKey = ListKey | 'dateFrom' | 'dateTo';

interface FilterRowsProps {
  rows: readonly { key: RowKey; label: string; placeholder: string }[];
  valueOf: (key: RowKey) => string;
  onOpen: (key: RowKey) => void;
  onClear: (key: RowKey) => void;
}

function FilterRows({ rows, valueOf, onOpen, onClear }: FilterRowsProps) {
  return (
    <View style={styles.group}>
      {rows.map(({ key, label, placeholder }, index) => (
        <View key={key} style={index > 0 && layout.dividerTop}>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={`${label}: ${valueOf(key) || placeholder}`}
            style={({ pressed }) => [layout.rowMd, styles.row, pressed && layout.pressed]}
            onPress={() => onOpen(key)}
          >
            <View style={layout.growTight}>
              <AppText variant="label" tone="faint">
                {label}
              </AppText>
              <AppText numberOfLines={1} style={!valueOf(key) && layout.textFaint}>
                {valueOf(key) || placeholder}
              </AppText>
            </View>
            {valueOf(key) ? (
              <Pressable accessibilityLabel={`Clear ${label.toLowerCase()}`} hitSlop={10} onPress={() => onClear(key)}>
                <X size={16} color={colors.faint} />
              </Pressable>
            ) : (
              <ChevronRight size={16} color={colors.faint} />
            )}
          </Pressable>
        </View>
      ))}
    </View>
  );
}

interface Props {
  filters: TransactionFilters;
  onApply: (filters: TransactionFilters) => void;
  onClose: () => void;
}

/**
 * The web's filter panel as a sheet: note, date range, accounts, payees,
 * categories, tags and pending-only. Edits a copy; Apply hands it back.
 */
export function TransactionFilterSheet({ filters: initial, onApply, onClose }: Props) {
  const [filters, setFilters] = useState(initial);
  const [overlay, setOverlay] = useState<RowKey | null>(null);
  const names = useFilterNames();
  const lists = useFilterLists();
  const openList = lists.find((list) => list.key === overlay);
  const openDate = DATES.find((date) => date.key === overlay);
  const rangeWrong = Boolean(filters.dateFrom && filters.dateTo && filters.dateFrom > filters.dateTo);

  const set = (patch: Partial<TransactionFilters>) => setFilters((current) => ({ ...current, ...patch }));
  const toggle = (key: ListKey, id: string) => {
    const others = filters[key].filter((x) => x !== id);
    set({ [key]: others.length < filters[key].length ? others : [...others, id] });
  };
  const rowProps = {
    valueOf: (key: RowKey) =>
      key === 'dateFrom' || key === 'dateTo'
        ? filters[key] && formatDayMonthYear(filters[key])
        : filters[key].map((id) => names[key].get(id) ?? 'Unknown').join(', '),
    onOpen: setOverlay,
    onClear: (key: RowKey) => set({ [key]: EMPTY_FILTERS[key] })
  };

  return (
    <Modal visible transparent statusBarTranslucent navigationBarTranslucent animationType="slide" onRequestClose={onClose}>
      <SheetOverlay
        title="Filters"
        onClose={onClose}
        size="tall"
        headerRight={
          hasActiveFilters(filters) ? (
            <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setFilters(EMPTY_FILTERS)}>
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
        <ScrollView
          contentContainerStyle={layout.sheetBody}
          keyboardShouldPersistTaps="handled"
          showsVerticalScrollIndicator={false}
        >
          <TextField
            label="Note contains"
            value={filters.note}
            placeholder="Any note"
            onChangeText={(note) => set({ note })}
            returnKeyType="done"
          />
          <FilterRows rows={DATES} {...rowProps} />
          {rangeWrong ? (
            <AppText variant="caption" tone="danger">
              From is after To.
            </AppText>
          ) : null}
          <FilterRows rows={lists} {...rowProps} />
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
      {openList ? (
        <PickerOverlay
          title={openList.label}
          options={openList.options}
          selectedIds={filters[openList.key]}
          clearLabel={openList.placeholder}
          onSelect={(id) => (id ? toggle(openList.key, id) : set({ [openList.key]: [] }))}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {openDate ? (
        <DatePickerOverlay
          title={openDate.label}
          value={filters[openDate.key] || todayKey()}
          onSelect={(date) => {
            set({ [openDate.key]: date });
            setOverlay(null);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
  group: {
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md
  },
  row: {
    minHeight: 56,
    paddingVertical: spacing.sm
  }
});
