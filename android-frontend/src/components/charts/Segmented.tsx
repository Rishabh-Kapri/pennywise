import { Pressable, StyleSheet, View } from 'react-native';
import { layout } from '../layout';
import { AppText } from '../AppText';
import { colors, radii, spacing } from '../../theme';

export function Segmented<T extends string>({
  options,
  value,
  onChange
}: {
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
}) {
  return (
    <View style={styles.segmented}>
      {options.map((option) => {
        const active = option.value === value;
        return (
          <Pressable
            key={option.value}
            accessibilityRole="button"
            accessibilityState={{ selected: active }}
            style={[styles.segment, active && styles.segmentActive]}
            onPress={() => onChange(option.value)}
          >
            <AppText variant="caption" weight="semibold" style={active ? styles.segmentActiveText : layout.textMuted}>
              {option.label}
            </AppText>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  segmented: {
    flexDirection: 'row',
    backgroundColor: colors.surfaceStrong,
    borderRadius: radii.full,
    padding: 3
  },
  segment: {
    minHeight: 30,
    justifyContent: 'center',
    paddingHorizontal: spacing.md,
    borderRadius: radii.full
  },
  segmentActive: {
    backgroundColor: colors.surfaceTertiary
  },
  segmentActiveText: {
    color: colors.text
  }
});
