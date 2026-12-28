import { StyleSheet, View } from 'react-native';
import { Caption } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';

/** Which page is on screen, over the bottom of a full-screen PDF. Nothing for a single page. */
export function PdfPageBadge({ page, pageCount }: { page: number; pageCount: number }) {
  if (pageCount <= 1) return null;
  return (
    <View style={styles.badge}>
      <Caption tabular>
        {page} / {pageCount}
      </Caption>
    </View>
  );
}

const styles = StyleSheet.create({
  badge: {
    position: 'absolute',
    alignSelf: 'center',
    bottom: spacing.xl,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs,
    borderRadius: radii.full,
    backgroundColor: colors.scrim
  }
});
