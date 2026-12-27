import { Image, Pressable, StyleSheet, View } from 'react-native';
import { FileText } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { formatCurrency, formatShortDate } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';
import type { DocumentListItem } from '../types';

export function DocumentTile({
  doc,
  thumbnail,
  onPress
}: {
  doc: DocumentListItem;
  thumbnail?: string;
  onPress: () => void;
}) {
  return (
    <Pressable
      style={({ pressed }) => [styles.tile, pressed && layout.pressed]}
      onPress={onPress}
      android_ripple={{ color: colors.surfaceTertiary }}
    >
      {thumbnail ? (
        <Image source={{ uri: thumbnail }} style={styles.thumb} />
      ) : (
        <View style={styles.thumbFallback}>
          <FileText size={26} color={colors.muted} />
          {doc.mimeType === 'application/pdf' ? (
            <AppText variant="caption" tone="faint" style={styles.pdfBadge}>
              PDF
            </AppText>
          ) : null}
        </View>
      )}
      <View style={styles.tileMeta}>
        <AppText weight="medium" numberOfLines={1} style={styles.tileTitle}>
          {doc.payeeName || doc.fileName}
        </AppText>
        <Caption numberOfLines={1} style={styles.tileSub}>
          {formatShortDate(doc.transactionDate)} · {formatCurrency(Math.abs(doc.transactionAmount))}
        </Caption>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  tile: {
    flex: 1,
    borderRadius: radii.md,
    backgroundColor: colors.surface,
    overflow: 'hidden'
  },
  thumb: {
    width: '100%',
    aspectRatio: 4 / 3,
    backgroundColor: colors.surfaceStrong
  },
  thumbFallback: {
    width: '100%',
    aspectRatio: 4 / 3,
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
    backgroundColor: colors.surfaceStrong
  },
  pdfBadge: {
    fontSize: 10,
    letterSpacing: 1
  },
  tileMeta: {
    padding: spacing.sm,
    gap: 1
  },
  tileTitle: {
    fontSize: 13
  },
  tileSub: {
    fontSize: 11
  }
});
