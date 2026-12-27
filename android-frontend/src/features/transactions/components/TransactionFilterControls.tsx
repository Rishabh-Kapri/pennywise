import { Pressable, StyleSheet, View } from 'react-native';
import { SlidersHorizontal, Sparkles } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';

export function FilterButton({ count, onPress }: { count: number; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={count ? `Filters, ${count} on` : 'Filters'}
      style={({ pressed }) => [styles.filterButton, count > 0 && styles.filterButtonOn, pressed && layout.pressed]}
      onPress={onPress}
    >
      <SlidersHorizontal size={18} color={count ? colors.background : colors.text} />
      {count ? (
        <AppText variant="caption" weight="bold" style={styles.filterActiveText}>
          {count}
        </AppText>
      ) : null}
    </Pressable>
  );
}

const REVIEW_OPTIONS = [
  { id: 'all', label: 'All' },
  { id: 'review', label: 'Needs review' }
] as const;

/** Everything, or only what still needs review. Pressing "Needs review" again goes back to everything. */
export function ReviewChips({
  pendingOnly,
  reviewCount,
  onChange
}: {
  pendingOnly: boolean;
  reviewCount: number;
  onChange: (pendingOnly: boolean) => void;
}) {
  return (
    <View style={layout.columns}>
      {REVIEW_OPTIONS.map(({ id, label }) => {
        const review = id === 'review';
        const active = pendingOnly === review;
        return (
          <Pressable
            key={id}
            style={[styles.filterChip, active && styles.filterChipActive]}
            onPress={() => onChange(review && !pendingOnly)}
          >
            {review ? <Sparkles size={12} color={active ? colors.background : colors.muted} /> : null}
            <AppText variant="caption" weight="semibold" style={active ? styles.filterActiveText : layout.textMuted}>
              {label}
              {review && reviewCount && !active ? ` ${reviewCount}` : ''}
            </AppText>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  filterButton: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 4,
    minWidth: 44,
    height: 44,
    borderRadius: 22,
    paddingHorizontal: spacing.md,
    backgroundColor: colors.surface
  },
  filterButtonOn: {
    backgroundColor: colors.text
  },
  filterChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    minHeight: 34,
    paddingHorizontal: spacing.md,
    borderRadius: radii.full,
    backgroundColor: colors.surface
  },
  filterChipActive: {
    backgroundColor: colors.text
  },
  filterActiveText: {
    color: colors.background
  }
});
