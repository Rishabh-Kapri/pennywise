import { StyleSheet } from 'react-native';
import { colors, radii, spacing } from '../theme';

const round = (size: number) => ({
  width: size,
  height: size,
  borderRadius: size / 2,
  alignItems: 'center' as const,
  justifyContent: 'center' as const,
  backgroundColor: colors.surfaceStrong
});

/**
 * The style rules most screens need. A screen's own sheet keeps only what is
 * particular to it, so add here only what several unrelated files share.
 */
export const layout = StyleSheet.create({
  /** a row, centred across, by the size of its gap */
  rowXs: { flexDirection: 'row', alignItems: 'center', gap: spacing.xs },
  rowSm: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  rowMd: { flexDirection: 'row', alignItems: 'center', gap: spacing.md },
  rowBetween: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: spacing.md },
  /** a row whose children stretch to the same height */
  columns: { flexDirection: 'row', gap: spacing.sm },
  columnsMd: { flexDirection: 'row', gap: spacing.md },
  wrap: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },

  gapXs: { gap: spacing.xs },
  gapSm: { gap: spacing.sm },
  gapMd: { gap: spacing.md },
  gapLg: { gap: spacing.lg },
  gapXl: { gap: spacing.xl },

  padYXs: { paddingVertical: spacing.xs },
  fill: { flex: 1 },
  /** takes the rest of a row and lets its text truncate */
  grow: { flex: 1, minWidth: 0 },
  growTight: { flex: 1, minWidth: 0, gap: 2 },
  growDense: { flex: 1, minWidth: 0, gap: 1 },
  shrink: { flexShrink: 1 },
  canvas: { flex: 1, backgroundColor: colors.background },
  sheetBody: { gap: spacing.lg, paddingBottom: spacing.lg },

  iconButton: round(38),
  iconButtonMd: round(36),
  iconButtonSm: round(34),

  input: {
    minHeight: 46,
    borderRadius: radii.md,
    paddingHorizontal: spacing.md,
    color: colors.text,
    backgroundColor: colors.surfaceStrong,
    fontSize: 15
  },
  /** a warning in its own tinted row */
  notice: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    borderRadius: radii.md,
    backgroundColor: colors.warningMuted,
    padding: spacing.md
  },

  pressed: { opacity: 0.7 },
  disabled: { opacity: 0.45 },
  dividerTop: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border },

  tintPrimary: { backgroundColor: colors.primaryMuted },
  tintSuccess: { backgroundColor: colors.successMuted },
  tintWarning: { backgroundColor: colors.warningMuted },
  tintDanger: { backgroundColor: colors.dangerMuted },
  tintStrong: { backgroundColor: colors.surfaceStrong },

  textCenter: { textAlign: 'center' },
  textMuted: { color: colors.muted },
  textFaint: { color: colors.faint },
  textPrimary: { color: colors.primary },
  textWarning: { color: colors.warning },
  textDanger: { color: colors.danger },
  textOnHero: { color: colors.onHero },
  textOnHeroMuted: { color: colors.onHeroMuted }
});
