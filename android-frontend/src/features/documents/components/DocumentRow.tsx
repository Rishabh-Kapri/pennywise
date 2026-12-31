import { Image, Pressable, StyleSheet, View } from 'react-native';
import { FileText } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { layout } from '../../../components/layout';
import { colors, radii } from '../../../theme';
import { formatCurrency, formatShortDate } from '../../../utils/date';
import type { ReadWith } from '../reading';
import type { DocumentListItem } from '../types';
import { ReadingDetails } from './ReadingDetails';

/** A document with what was read off it. Its top opens the document. */
export function DocumentRow({
  doc,
  thumbnail,
  canEdit,
  onPress,
  onRead
}: {
  doc: DocumentListItem;
  thumbnail?: string;
  canEdit: boolean;
  onPress: () => void;
  onRead: (pick?: ReadWith) => void;
}) {
  return (
    <Card style={layout.gapMd}>
      <Pressable accessibilityRole="button" style={({ pressed }) => [layout.rowMd, pressed && layout.pressed]} onPress={onPress}>
        {thumbnail ? (
          <Image source={{ uri: thumbnail }} style={styles.thumb} />
        ) : (
          <View style={[styles.thumb, styles.fallback]}>
            <FileText size={20} color={colors.muted} />
          </View>
        )}
        <View style={layout.growTight}>
          <AppText weight="medium" numberOfLines={1}>
            {doc.payeeName || doc.fileName}
          </AppText>
          <Caption numberOfLines={1}>
            {formatShortDate(doc.transactionDate)} · {formatCurrency(Math.abs(doc.transactionAmount))}
          </Caption>
        </View>
      </Pressable>
      {doc.reading ? <ReadingDetails reading={doc.reading} canEdit={canEdit && doc.readable !== false} onRead={onRead} /> : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  thumb: {
    width: 48,
    height: 48,
    borderRadius: radii.sm,
    backgroundColor: colors.surfaceStrong
  },
  fallback: {
    alignItems: 'center',
    justifyContent: 'center'
  }
});
