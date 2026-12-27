import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import type { PeriodId } from '../hooks/useDocumentFilters';
import type { DocumentKind } from '../types';

const KIND_CHIPS: { id: DocumentKind; label: string }[] = [
  { id: '', label: 'All' },
  { id: 'image', label: 'Photos' },
  { id: 'pdf', label: 'PDFs' }
];

const PERIOD_CHIPS: { id: PeriodId; label: string }[] = [
  { id: 'all', label: 'Any time' },
  { id: 'month', label: 'This month' },
  { id: 'quarter', label: 'Last 3 months' },
  { id: 'year', label: 'This year' }
];

function FilterChip({ label, active, onPress }: { label: string; active: boolean; onPress: () => void }) {
  return (
    <Pressable style={[styles.chip, active && layout.tintPrimary]} onPress={onPress}>
      <AppText variant="caption" weight="medium" tone={active ? 'primary' : 'muted'}>
        {label}
      </AppText>
    </Pressable>
  );
}

/** One scrolling row: file kind, then period. */
export function DocumentFilterChips({
  kind,
  period,
  onKind,
  onPeriod
}: {
  kind: DocumentKind;
  period: PeriodId;
  onKind: (kind: DocumentKind) => void;
  onPeriod: (period: PeriodId) => void;
}) {
  return (
    <ScrollView
      horizontal
      showsHorizontalScrollIndicator={false}
      contentContainerStyle={styles.chipRow}
      style={styles.chipScroll}
    >
      {KIND_CHIPS.map(({ id, label }) => (
        <FilterChip key={id || 'all'} label={label} active={kind === id} onPress={() => onKind(id)} />
      ))}

      <View style={styles.chipDivider} />

      {PERIOD_CHIPS.map(({ id, label }) => (
        <FilterChip key={id} label={label} active={period === id} onPress={() => onPeriod(id)} />
      ))}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  chipScroll: {
    flexGrow: 0
  },
  chipRow: {
    gap: spacing.sm,
    alignItems: 'center',
    paddingRight: spacing.lg
  },
  chip: {
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm,
    borderRadius: radii.full,
    backgroundColor: colors.surface
  },
  chipDivider: {
    width: StyleSheet.hairlineWidth,
    height: 20,
    backgroundColor: colors.border,
    marginHorizontal: spacing.xs
  }
});
