import { useState } from 'react';
import { ActivityIndicator, Image, Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { Download, Eye, FileText, Trash2, X } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { formatCurrency, formatShortDate } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';
import { downloadDocument } from '../downloadDocument';
import type { DocumentListItem } from '../types';
import { confirmDestructive } from '../../../utils/confirm';

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/**
 * Detail sheet for one document: the full-size image when there is one, plus
 * the transaction it belongs to and a delete action.
 */
export function DocumentDetail({
  doc,
  thumbnail,
  onClose,
  onDelete,
  onView
}: {
  doc: DocumentListItem;
  thumbnail?: string;
  onClose: () => void;
  onDelete: () => void;
  onView: () => void;
}) {
  const [isSaving, setIsSaving] = useState(false);

  const handleSave = async () => {
    if (isSaving) return;
    setIsSaving(true);
    await downloadDocument(doc);
    setIsSaving(false);
  };

  const confirmDelete = () => {
    confirmDestructive('Delete document', `Delete ${doc.fileName}?`, 'Delete', () => {
      onClose();
      onDelete();
    });
  };

  return (
    <Modal visible transparent animationType="slide" onRequestClose={onClose}>
      <View style={styles.sheetBackdrop}>
        <View style={styles.sheet}>
          <View style={styles.sheetHeader}>
            <AppText variant="heading" numberOfLines={1} style={layout.fill}>
              {doc.payeeName || doc.fileName}
            </AppText>
            <Pressable onPress={onClose} hitSlop={10} style={styles.sheetClose}>
              <X size={18} color={colors.text} />
            </Pressable>
          </View>

          <ScrollView showsVerticalScrollIndicator={false} contentContainerStyle={layout.sheetBody}>
            {thumbnail ? (
              <Image source={{ uri: thumbnail }} style={styles.sheetImage} resizeMode="contain" />
            ) : (
              <View style={styles.sheetPlaceholder}>
                <FileText size={34} color={colors.muted} />
                <Caption style={layout.textCenter}>
                  {doc.mimeType === 'application/pdf'
                    ? 'Tap View to read this PDF.'
                    : 'No preview available for this file type.'}
                </Caption>
              </View>
            )}

            <Card style={layout.gapSm}>
              <DetailRow label="Transaction" value={formatShortDate(doc.transactionDate)} />
              <DetailRow label="Amount" value={formatCurrency(Math.abs(doc.transactionAmount))} />
              {doc.accountName ? <DetailRow label="Account" value={doc.accountName} /> : null}
              {doc.categoryName ? <DetailRow label="Category" value={doc.categoryName} /> : null}
              <DetailRow label="File" value={doc.fileName} />
              <DetailRow label="Size" value={formatSize(doc.sizeBytes)} />
            </Card>

            <View style={layout.columnsMd}>
              <Pressable
                accessibilityRole="button"
                style={({ pressed }) => [styles.actionButton, layout.tintPrimary, pressed && layout.pressed]}
                onPress={onView}
              >
                <Eye size={16} color={colors.primary} />
                <AppText weight="semibold" tone="primary">
                  View
                </AppText>
              </Pressable>
              <Pressable
                accessibilityRole="button"
                disabled={isSaving}
                style={({ pressed }) => [
                  styles.actionButton,
                  layout.tintStrong,
                  pressed && layout.pressed,
                  isSaving && layout.pressed
                ]}
                onPress={() => void handleSave()}
              >
                {isSaving ? (
                  <ActivityIndicator size="small" color={colors.text} />
                ) : (
                  <Download size={16} color={colors.text} />
                )}
                <AppText weight="semibold">{isSaving ? 'Saving…' : 'Download'}</AppText>
              </Pressable>
            </View>

            <Pressable
              style={({ pressed }) => [styles.deleteButton, pressed && layout.pressed]}
              onPress={confirmDelete}
            >
              <Trash2 size={16} color={colors.danger} />
              <AppText weight="semibold" tone="danger">
                Delete document
              </AppText>
            </Pressable>
          </ScrollView>
        </View>
      </View>
    </Modal>
  );
}

function DetailRow({ label, value }: { label: string; value: string }) {
  return (
    <View style={styles.detailRow}>
      <Caption>{label}</Caption>
      <AppText variant="caption" weight="medium" numberOfLines={1} style={styles.detailValue}>
        {value}
      </AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  /* detail sheet */
  sheetBackdrop: {
    flex: 1,
    justifyContent: 'flex-end',
    backgroundColor: colors.scrim
  },
  sheet: {
    maxHeight: '88%',
    backgroundColor: colors.background,
    borderTopLeftRadius: radii.xl,
    borderTopRightRadius: radii.xl,
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.lg,
    paddingBottom: spacing.xl
  },
  sheetHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    marginBottom: spacing.lg
  },
  sheetClose: {
    width: 32,
    height: 32,
    borderRadius: 16,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  sheetImage: {
    width: '100%',
    height: 280,
    borderRadius: radii.md,
    backgroundColor: colors.surface
  },
  sheetPlaceholder: {
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    height: 180,
    borderRadius: radii.md,
    paddingHorizontal: spacing.xl,
    backgroundColor: colors.surface
  },
  detailRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.lg
  },
  detailValue: {
    flexShrink: 1,
    textAlign: 'right'
  },
  actionButton: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    minHeight: 46,
    borderRadius: radii.full
  },
  deleteButton: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    minHeight: 46,
    borderRadius: radii.full,
    backgroundColor: colors.dangerMuted
  }
});
