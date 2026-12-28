import type { ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { AppText, Caption } from '../AppText';
import { colors, radii, spacing } from '../../theme';

/** Label, big figure, one line of context. */
export function Stat({
  label,
  value,
  detail,
  color,
  tone
}: {
  label: string;
  value: string;
  detail?: ReactNode;
  color?: string;
  tone?: 'success' | 'danger';
}) {
  return (
    <View style={styles.stat}>
      <View style={styles.statLabel}>
        {color ? <View style={[styles.swatch, { backgroundColor: color }]} /> : null}
        <Caption numberOfLines={1}>{label}</Caption>
      </View>
      <AppText variant="heading" tabular tone={tone} numberOfLines={1} adjustsFontSizeToFit>
        {value}
      </AppText>
      {detail ? (
        <AppText variant="caption" tone="faint">
          {detail}
        </AppText>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  swatch: {
    width: 9,
    height: 9,
    borderRadius: 3
  },
  stat: {
    flex: 1,
    minWidth: 140,
    gap: 2,
    backgroundColor: colors.surface,
    borderRadius: radii.lg,
    padding: spacing.lg
  },
  statLabel: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6
  }
});
