import { useEffect, useState } from 'react';
import { ActivityIndicator, Image, Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import Pdf from 'react-native-pdf';
import * as FileSystem from 'expo-file-system/legacy';
import { X } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { colors, spacing } from '../../../theme';
import { ensureDocumentCached, type DocumentFileRef } from '../documentFile';
import { errorText } from '../../../utils/errors';
import { PdfPageBadge } from './PdfPageBadge';

/**
 * Full-screen, in-app view of one document. The body is read from the app's
 * private cache — nothing is written to the gallery or Downloads by opening
 * this, which is what separates viewing from the explicit save action.
 *
 * Images render through <Image> and emails as text; everything else goes to <Pdf>, which
 * rasterises natively from the same cached file. Passing it the local path
 * rather than the API URL keeps the request out of the native layer, so the
 * body is fetched once, with our auth headers, by ensureDocumentCached.
 */
export function DocumentViewer({
  doc,
  title,
  onClose
}: {
  doc: DocumentFileRef;
  title: string;
  onClose: () => void;
}) {
  const [localUri, setLocalUri] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pageCount, setPageCount] = useState(0);
  const [page, setPage] = useState(1);

  const isImage = doc.mimeType.startsWith('image/');
  const isText = doc.mimeType === 'text/plain';
  const [text, setText] = useState('');

  useEffect(() => {
    let cancelled = false;
    ensureDocumentCached(doc)
      .then(async (uri) => {
        const body = isText ? await FileSystem.readAsStringAsync(uri) : '';
        if (cancelled) return;
        setText(body);
        setLocalUri(uri);
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(errorText(err, 'Could not open this document'));
      });
    return () => {
      cancelled = true;
    };
  }, [doc, isText]);

  return (
    <Modal visible transparent={false} animationType="fade" onRequestClose={onClose} statusBarTranslucent>
      <View style={layout.canvas}>
        <View style={styles.header}>
          <AppText variant="heading" numberOfLines={1} style={layout.fill}>
            {title}
          </AppText>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Close viewer"
            onPress={onClose}
            hitSlop={10}
            style={({ pressed }) => [layout.iconButtonSm, pressed && layout.pressed]}
          >
            <X size={18} color={colors.text} />
          </Pressable>
        </View>

        {error ? (
          <View style={styles.centered}>
            <AppText variant="caption" tone="danger" style={layout.textCenter}>
              {error}
            </AppText>
          </View>
        ) : !localUri ? (
          <View style={styles.centered}>
            <ActivityIndicator color={colors.primary} />
            <Caption>Opening…</Caption>
          </View>
        ) : isText ? (
          <ScrollView style={layout.fill} contentContainerStyle={styles.textContent}>
            <AppText selectable>{text}</AppText>
          </ScrollView>
        ) : isImage ? (
          <ScrollView
            style={layout.fill}
            contentContainerStyle={styles.imageContent}
            maximumZoomScale={4}
            minimumZoomScale={1}
            centerContent
          >
            <Image source={{ uri: localUri }} style={styles.image} resizeMode="contain" />
          </ScrollView>
        ) : (
          <>
            <Pdf
              source={{ uri: localUri }}
              style={styles.pdf}
              trustAllCerts={false}
              onLoadComplete={(pages) => setPageCount(pages)}
              onPageChanged={(current) => setPage(current)}
              onError={(err: unknown) =>
                setError(errorText(err, 'This document could not be opened'))
              }
            />
            <PdfPageBadge page={page} pageCount={pageCount} />
          </>
        )}
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.xxl,
    paddingBottom: spacing.md
  },
  centered: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.md,
    paddingHorizontal: spacing.xxl
  },
  textContent: {
    padding: spacing.lg
  },
  pdf: {
    flex: 1,
    width: '100%',
    backgroundColor: colors.background
  },
  imageContent: {
    flexGrow: 1,
    justifyContent: 'center'
  },
  image: {
    width: '100%',
    height: '100%'
  }
});
