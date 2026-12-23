import { StyleSheet } from 'react-native';
import { colors, radii, spacing } from '../../theme';

export const planStyles = StyleSheet.create({
  block: { gap: spacing.md },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  grow: { flex: 1, minWidth: 0 },
  center: { flex: 1, textAlign: 'center' },
  wrap: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },
  stats: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.md },
  line: { gap: 5, paddingVertical: spacing.xs },
  bar: { height: 8, borderRadius: 4, backgroundColor: colors.surfaceStrong },
  barFill: { position: 'absolute', top: 0, bottom: 0, left: 0, borderRadius: 4, backgroundColor: colors.primary },
  barMark: { position: 'absolute', top: -3, width: 2, height: 14, marginLeft: -1, backgroundColor: colors.text },
  checkRow: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm, minHeight: 44 },
  checkMark: { width: 22, height: 22, alignItems: 'center', justifyContent: 'center', borderRadius: 6, borderWidth: 1, borderColor: colors.borderLight },
  detail: { gap: spacing.sm, padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.surfaceStrong }
});
