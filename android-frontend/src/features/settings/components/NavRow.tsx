import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronRight } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { IconTile } from '../../../components/IconTile';
import { colors, spacing } from '../../../theme';

export function NavRow({
  icon,
  label,
  description,
  onPress,
  divider
}: {
  icon: ReactNode;
  label: string;
  description: string;
  onPress: () => void;
  divider?: boolean;
}) {
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      android_ripple={{ color: colors.surfaceStrong }}
      style={({ pressed }) => [styles.navRow, divider && layout.dividerTop, pressed && layout.pressed]}
    >
      <IconTile size={38}>{icon}</IconTile>
      <View style={styles.navMain}>
        <AppText weight="medium">{label}</AppText>
        <Caption>{description}</Caption>
      </View>
      <ChevronRight size={18} color={colors.muted} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  navRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingVertical: spacing.md
  },
  navMain: {
    flex: 1,
    gap: 1
  }
});
