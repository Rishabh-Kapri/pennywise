import { useState } from 'react';
import { Image, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { Camera, Download, FileText, Images, ScanLine, Trash2, type LucideIcon } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import type { TransactionDocument } from '../types';
import { downloadDocument } from '../../documents/downloadDocument';
import { pickDocument, pickFromCamera, pickFromGallery, type PickedFile } from '../../documents/pickFiles';
import { useTransactionDocuments } from '../hooks/useTransactionDocuments';
import { DocumentViewer } from '../../documents/components/DocumentViewer';
import { ReceiptSplit, type ReceiptSplitProps } from './ReceiptSplit';

function formatSize(bytes: number) {
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function DocumentTile({
  doc,
  thumbnail,
  onView,
  onRemove
}: {
  doc: TransactionDocument;
  thumbnail?: string;
  onView: () => void;
  onRemove: () => void;
}) {
  return (
    <View style={styles.docTile}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`View ${doc.fileName}`}
        onPress={onView}
      >
        {thumbnail ? (
          <Image source={{ uri: thumbnail }} style={styles.docThumb} />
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
        onPress={() => void downloadDocument(doc)}
        hitSlop={8}>
        <Download size={14} color={colors.text} />
      </Pressable>
      <Pressable style={styles.docDelete} onPress={onRemove} hitSlop={8}>
        <Trash2 size={14} color={colors.danger} />
      </Pressable>
    </View>
  );
}

function CaptureButton({
  Icon,
  label,
  primary,
  disabled,
  onPress
}: {
  Icon: LucideIcon;
  label: string;
  primary?: boolean;
  disabled: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      style={[styles.actionBtn, primary && styles.actionBtnPrimary, disabled && layout.disabled]}
      onPress={onPress}
      disabled={disabled}
    >
      <Icon size={16} color={colors.text} />
      <AppText weight="medium">{label}</AppText>
    </Pressable>
  );
}

/** Receipts/documents list + capture for a transaction. */
export function TransactionAttachments({
  transactionId,
  split
}: {
  transactionId: string;
  /** Set when the payment can be split by what its receipt says. */
  split?: ReceiptSplitProps;
}) {
  const [viewing, setViewing] = useState<TransactionDocument | null>(null);

  const { documents, thumbs, isBusy, progress, error, uploadMany, scan, remove } = useTransactionDocuments(transactionId);
  const attached = documents.filter((doc) => !doc.fromBill);
  const receipts = documents.filter((doc) => !doc.fromBill || doc.emailedReceipt);
  const pick = async (choose: () => Promise<PickedFile[]>) => uploadMany(await choose());

  return (
    <View style={layout.gapSm}>
      <AppText weight="semibold">Receipts</AppText>

      {documents.length > 0 && (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={layout.gapSm}>
          {documents.map((doc) => (
            <DocumentTile
              key={doc.id}
              doc={doc}
              thumbnail={thumbs[doc.id]}
              onView={() => setViewing(doc)}
              onRemove={() => remove(doc)}
            />
          ))}
        </ScrollView>
      )}

      {viewing ? (
        <DocumentViewer doc={viewing} title={viewing.fileName} onClose={() => setViewing(null)} />
      ) : null}

      <View style={layout.wrap}>
        <CaptureButton Icon={ScanLine} label="Scan" primary disabled={isBusy} onPress={() => void scan()} />
        <CaptureButton Icon={Camera} label="Camera" disabled={isBusy} onPress={() => void pick(pickFromCamera)} />
        <CaptureButton Icon={Images} label="Gallery" disabled={isBusy} onPress={() => void pick(pickFromGallery)} />
        <CaptureButton Icon={FileText} label="File" disabled={isBusy} onPress={() => void pick(pickDocument)} />
      </View>

      {isBusy && (
        <AppText muted>{progress ? `Uploading ${progress.done} of ${progress.total}…` : 'Uploading…'}</AppText>
      )}
      {error && <AppText style={layout.textDanger}>{error}</AppText>}
      {split && receipts.length > 0 ? (
        // a new or deleted document changes what was read, so it starts over
        <ReceiptSplit key={receipts.map((doc) => doc.id).join()} transactionId={transactionId} canRead={attached.length > 0} {...split} />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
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
  }
});
