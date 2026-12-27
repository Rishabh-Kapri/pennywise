import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronLeft, ChevronRight } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { colors, radii } from '../../../theme';

export function MonthStepper({ label, onMove }: { label: string; onMove: (delta: number) => void }) {
  return (
    <View style={styles.monthStepper}>
      <Pressable
        accessibilityLabel="Previous month"
        style={({ pressed }) => [styles.stepButton, pressed && styles.pressed]}
        onPress={() => onMove(-1)}
      >
        <ChevronLeft size={18} color={colors.text} />
      </Pressable>
      <AppText variant="caption" weight="semibold" style={styles.monthText}>
        {label}
      </AppText>
      <Pressable
        accessibilityLabel="Next month"
        style={({ pressed }) => [styles.stepButton, pressed && styles.pressed]}
        onPress={() => onMove(1)}
      >
        <ChevronRight size={18} color={colors.text} />
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  monthStepper: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.surface,
    borderRadius: radii.full,
    padding: 3
  },
  stepButton: {
    width: 34,
    height: 34,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong
  },
  monthText: {
    minWidth: 92,
    textAlign: 'center'
  },
  pressed: {
    opacity: 0.6
  }
});
