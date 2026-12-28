import { useCallback, useEffect, useState } from 'react';
import { Alert, Image, Pressable, ScrollView, StyleSheet, ToastAndroid, View } from 'react-native';
import { Camera, Download, FileText, Images, ScanLine, Trash2 } from 'lucide-react-native';
import * as ImagePicker from 'expo-image-picker';
import * as DocumentPicker from 'expo-document-picker';
import DocumentScanner from 'react-native-document-scanner-plugin';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import type { TransactionDocument } from '../types';
import { ensureDocumentCached, saveDocumentToDevice } from '../../documents/documentFile';
import { DocumentViewer } from '../../documents/components/DocumentViewer';
import { ReceiptSplit, type ReceiptSplitProps } from './ReceiptSplit';

type PickedFile = { uri: string; name: string; type: string };

/** keep in step with service.MaxScanPages on the API */
const MAX_SCAN_PAGES = 20;

function formatSize(bytes: number) {
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/** Alert-based yes/no, so the capture loop can await the user's choice. */
function confirmAsync(title: string, message: string, confirmLabel: string): Promise<boolean> {
  return new Promise((resolve) => {
    Alert.alert(
      title,
      message,
      [
        { text: 'Done', style: 'cancel', onPress: () => resolve(false) },
        { text: confirmLabel, onPress: () => resolve(true) }
      ],
      { cancelable: true, onDismiss: () => resolve(false) }
    );
  });
}

function assetToFile(
  asset: { uri: string; fileName?: string | null; mimeType?: string | null },
  index: number
): PickedFile {
  return {
    uri: asset.uri,
    name: asset.fileName ?? `receipt-${Date.now()}-${index + 1}.jpg`,
    type: asset.mimeType ?? 'image/jpeg'
  };
}

/**
 * Receipts/documents list + capture for a transaction. Image previews are
 * downloaded with auth headers into the cache directory (plain <Image src>
 * can't send Authorization).
 */
export function TransactionAttachments({
  transactionId,
  split
}: {
  transactionId: string;
  /** Set when the payment can be split by what its receipt says. */
  split?: ReceiptSplitProps;
}) {
  const [viewing, setViewing] = useState<TransactionDocument | null>(null);

  const download = async (doc: TransactionDocument) => {
    try {
      const result = await saveDocumentToDevice(doc);
      if (result.status === 'saved') {
        ToastAndroid.show(`Saved ${result.fileName}`, ToastAndroid.SHORT);
      }
    } catch (err: unknown) {
      Alert.alert('Download failed', err instanceof Error ? err.message : 'Could not save this document.');
    }
  };

  const [documents, setDocuments] = useState<TransactionDocument[]>([]);
  const receipts = documents.filter((doc) => !doc.fromBill);
  const [thumbs, setThumbs] = useState<Record<string, string>>({});
  const [isBusy, setIsBusy] = useState(false);
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const [error, setError] = useState<string | null>(null);

  const loadThumb = useCallback(async (doc: TransactionDocument) => {
    if (!doc.mimeType.startsWith('image/')) return;
    try {
      const target = await ensureDocumentCached(doc);
      setThumbs((prev) => ({ ...prev, [doc.id]: target }));
    } catch {
      // preview failures are non-fatal
    }
  }, []);

  const refresh = useCallback(async () => {
    try {
      setError(null);
      const docs = await apiClient.get<TransactionDocument[]>(`transactions/${transactionId}/documents`);
      setDocuments(docs ?? []);
      for (const doc of docs ?? []) void loadThumb(doc);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load documents');
    }
  }, [transactionId, loadThumb]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  /**
   * Uploads a batch one file at a time — the API takes a single `file` part per
   * request, which keeps the per-file size cap and mime sniffing meaningful.
   * A failure part-way keeps the already-uploaded pages.
   */
  const uploadMany = async (files: PickedFile[]) => {
    if (files.length === 0) return;
    setIsBusy(true);
    setError(null);
    setProgress({ done: 0, total: files.length });
    const failures: string[] = [];

    for (const [index, file] of files.entries()) {
      try {
        const form = new FormData();
        // React Native FormData file part
        form.append('file', { uri: file.uri, name: file.name, type: file.type } as unknown as Blob);
        const doc = await apiClient.postForm<TransactionDocument>(`transactions/${transactionId}/documents`, form);
        setDocuments((docs) => [...docs, doc]);
        void loadThumb(doc);
      } catch (err) {
        failures.push(file.name);
        console.log('[receipts] upload failed', file.name, err);
      }
      setProgress({ done: index + 1, total: files.length });
    }

    if (failures.length > 0) {
      setError(
        failures.length === files.length
          ? 'Failed to upload'
          : `Uploaded ${files.length - failures.length} of ${files.length}; ${failures.length} failed`
      );
    }
    setProgress(null);
    setIsBusy(false);
  };

  /**
   * Document scan: ML Kit's scanner handles edge detection, perspective
   * correction, the cleaned-up "scanned" look and page reordering, then the
   * server merges the pages into a single PDF.
   */
  const scanDocuments = async () => {
    let scannedImages: string[] | undefined;
    try {
      ({ scannedImages } = await DocumentScanner.scanDocument({ maxNumDocuments: MAX_SCAN_PAGES }));
    } catch (err) {
      setError('Scanning is unavailable on this build');
      console.log('[receipts] scanner unavailable', err);
      return;
    }
    if (!scannedImages || scannedImages.length === 0) return;

    setIsBusy(true);
    setError(null);
    setProgress(null);
    try {
      const form = new FormData();
      scannedImages.forEach((uri, index) => {
        form.append('pages', {
          uri,
          name: `page-${index + 1}.jpg`,
          type: 'image/jpeg'
        } as unknown as Blob);
      });
      const doc = await apiClient.postForm<TransactionDocument>(
        `transactions/${transactionId}/documents/scan`,
        form
      );
      setDocuments((docs) => [...docs, doc]);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to upload scan');
    } finally {
      setIsBusy(false);
    }
  };

  /**
   * Multi-shot capture: the camera reopens after each frame so a stack of bills
   * can be scanned in one go, then the whole batch uploads together.
   */
  const pickFromCamera = async () => {
    const { status } = await ImagePicker.requestCameraPermissionsAsync();
    if (status !== 'granted') return;

    const captured: PickedFile[] = [];
    for (;;) {
      const result = await ImagePicker.launchCameraAsync({ quality: 0.7 });
      const asset = result.assets?.[0];
      if (result.canceled || !asset) break;

      captured.push(assetToFile(asset, captured.length));
      const more = await confirmAsync(
        'Scan another?',
        `${captured.length} ${captured.length === 1 ? 'bill' : 'bills'} captured.`,
        'Scan another'
      );
      if (!more) break;
    }

    await uploadMany(captured);
  };

  const pickFromGallery = async () => {
    const result = await ImagePicker.launchImageLibraryAsync({
      quality: 0.7,
      allowsMultipleSelection: true,
      selectionLimit: 10
    });
    if (result.canceled) return;
    await uploadMany((result.assets ?? []).map(assetToFile));
  };

  const pickDocument = async () => {
    const result = await DocumentPicker.getDocumentAsync({
      type: ['application/pdf', 'image/*'],
      copyToCacheDirectory: true,
      multiple: true
    });
    if (result.canceled) return;
    await uploadMany(
      (result.assets ?? []).map((asset) => ({
        uri: asset.uri,
        name: asset.name,
        type: asset.mimeType ?? 'application/pdf'
      }))
    );
  };

  const remove = (doc: TransactionDocument) => {
    Alert.alert('Delete document', `Delete ${doc.fileName}?`, [
      { text: 'Cancel', style: 'cancel' },
      {
        text: 'Delete',
        style: 'destructive',
        onPress: () => {
          void (async () => {
            try {
              await apiClient.delete(`documents/${doc.id}`);
              setDocuments((docs) => docs.filter((item) => item.id !== doc.id));
            } catch (err) {
              setError(err instanceof Error ? err.message : 'Failed to delete');
            }
          })();
        }
      }
    ]);
  };

  return (
    <View style={styles.container}>
      <AppText weight="semibold">Receipts</AppText>

      {documents.length > 0 && (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.docRow}>
          {documents.map((doc) => (
            <View key={doc.id} style={styles.docTile}>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`View ${doc.fileName}`}
                onPress={() => setViewing(doc)}
              >
                {thumbs[doc.id] ? (
                  <Image source={{ uri: thumbs[doc.id] }} style={styles.docThumb} />
                ) : (
                  <View style={styles.docIconBox}>
                    <FileText size={26} color={colors.muted} />
                  </View>
                )}
              </Pressable>
              <AppText muted numberOfLines={1} style={styles.docName}>
                {doc.fileName}
              </AppText>
              <AppText muted style={styles.docSize}>
                {formatSize(doc.sizeBytes)}
              </AppText>
              <Pressable
                style={styles.docDownload}
                accessibilityLabel={`Download ${doc.fileName}`}
                onPress={() => void download(doc)}
                hitSlop={8}>
                <Download size={14} color={colors.text} />
              </Pressable>
              <Pressable style={styles.docDelete} onPress={() => remove(doc)} hitSlop={8}>
                <Trash2 size={14} color={colors.danger} />
              </Pressable>
            </View>
          ))}
        </ScrollView>
      )}

      {viewing ? (
        <DocumentViewer doc={viewing} title={viewing.fileName} onClose={() => setViewing(null)} />
      ) : null}

      <View style={styles.actionsRow}>
        <Pressable
          style={[styles.actionBtn, styles.actionBtnPrimary, isBusy && styles.actionBtnDisabled]}
          onPress={() => void scanDocuments()}
          disabled={isBusy}>
          <ScanLine size={16} color={colors.text} />
          <AppText weight="medium">Scan</AppText>
        </Pressable>
        <Pressable
          style={[styles.actionBtn, isBusy && styles.actionBtnDisabled]}
          onPress={() => void pickFromCamera()}
          disabled={isBusy}>
          <Camera size={16} color={colors.text} />
          <AppText weight="medium">Camera</AppText>
        </Pressable>
        <Pressable
          style={[styles.actionBtn, isBusy && styles.actionBtnDisabled]}
          onPress={() => void pickFromGallery()}
          disabled={isBusy}>
          <Images size={16} color={colors.text} />
          <AppText weight="medium">Gallery</AppText>
        </Pressable>
        <Pressable
          style={[styles.actionBtn, isBusy && styles.actionBtnDisabled]}
          onPress={() => void pickDocument()}
          disabled={isBusy}>
          <FileText size={16} color={colors.text} />
          <AppText weight="medium">File</AppText>
        </Pressable>
      </View>

      {isBusy && (
        <AppText muted>{progress ? `Uploading ${progress.done} of ${progress.total}…` : 'Uploading…'}</AppText>
      )}
      {error && <AppText style={styles.errorText}>{error}</AppText>}
      {split && receipts.length > 0 ? (
        // a new or deleted document changes what was read, so it starts over
        <ReceiptSplit key={receipts.map((doc) => doc.id).join()} transactionId={transactionId} {...split} />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    gap: spacing.sm
  },
  docRow: {
    gap: spacing.sm
  },
  docTile: {
    width: 92,
    gap: 2
  },
  docThumb: {
    width: 92,
    height: 92,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong
  },
  docIconBox: {
    width: 92,
    height: 92,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    alignItems: 'center',
    justifyContent: 'center'
  },
  docName: {
    fontSize: 11
  },
  docSize: {
    fontSize: 10
  },
  docDownload: {
    position: 'absolute',
    top: 4,
    left: 4,
    width: 24,
    height: 24,
    borderRadius: 12,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.scrim
  },
  docDelete: {
    position: 'absolute',
    top: 4,
    right: 4,
    width: 24,
    height: 24,
    borderRadius: 12,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.scrim
  },
  actionsRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.sm
  },
  // same borderless pill treatment as the location actions / Button "secondary"
  actionBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
    paddingHorizontal: spacing.lg,
    minHeight: 38,
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong
  },
  // the scan action is the primary way to add a bill, so it carries the accent
  actionBtnPrimary: {
    backgroundColor: colors.primaryMuted
  },
  actionBtnDisabled: {
    opacity: 0.45
  },
  errorText: {
    color: colors.danger
  }
});
