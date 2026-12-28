import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { layout } from '../../../components/layout';
import { colors, radii, spacing } from '../../../theme';
import type { Filter } from '../usePayeeList';

const FILTERS: { id: Filter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'rules', label: 'With rules' },
  { id: 'norules', label: 'No rules' },
  { id: 'unused', label: 'Unused' },
  { id: 'duplicates', label: 'Duplicates' },
  { id: 'transfers', label: 'Transfers' }
];

export function PayeeFilters({
  filter,
  counts,
  onChange
}: {
  filter: Filter;
  counts: Record<Filter, number>;
  onChange: (filter: Filter) => void;
}) {
  return (
    <View>
      <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={layout.gapSm}>
        {FILTERS.map((option) => {
          const active = filter === option.id;
          return (
            <Pressable
              key={option.id}
              style={[styles.chip, active && layout.tintPrimary]}
              onPress={() => onChange(option.id)}
            >
              <AppText variant="caption" weight="semibold" style={active ? layout.textPrimary : layout.textMuted}>
                {option.label} {counts[option.id]}
              </AppText>
            </Pressable>
          );
        })}
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  chip: {
    minHeight: 32,
    justifyContent: 'center',
    paddingHorizontal: spacing.md,
    borderRadius: radii.full,
    backgroundColor: colors.surface
  }
});
