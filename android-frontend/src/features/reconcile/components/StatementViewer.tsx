import { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, Modal, Pressable, StyleSheet, TextInput, ToastAndroid, View } from 'react-native';
import Pdf from 'react-native-pdf';
import { Download, X } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { ensureDocumentCached, saveDocumentToDevice, type DocumentFileRef } from '../../documents/documentFile';
import type { StatementImport } from '../types';

type ViewMode = 'original' | 'rebuilt';

/** Whether the uploaded file is a PDF that can be shown as it is; a bank's CSV export isn't. */
export function statementHasOriginalPdf(imp: Pick<StatementImport, 'hasFile' | 'fileName'>): boolean {
  return !!imp.hasFile && !/\.csv$/i.test(imp.fileName);
}

function pdfName(fileName: string): string {
  const dot = fileName.lastIndexOf('.');
  return `${dot > 0 ? fileName.slice(0, dot) : fileName}.pdf`;
}

/**
 * A statement full screen. "Original" is the PDF that was uploaded (a locked
 * one asks for its password here, used only to render). "Rebuilt" is the
 * server's PDF of the rows that were read (`statements/:id/pdf`): the only
 * view of a CSV export, and a tidy one of any statement. Either can be saved.
 */
export function StatementViewer({ statement, title, onClose }: { statement: StatementImport; title: string; onClose: () => void }) {
  const hasOriginal = statementHasOriginalPdf(statement);
  const canRebuild = statement.status === 'ready';
  const [view, setView] = useState<ViewMode>(hasOriginal ? 'original' : 'rebuilt');

  const doc: DocumentFileRef = useMemo(
    () =>
      view === 'original'
        ? { id: statement.id, fileName: statement.fileName, mimeType: 'application/pdf', contentPath: `statements/${statement.id}/file` }
        : {
            id: `${statement.id}-rebuilt`,
            fileName: pdfName(statement.fileName),
            mimeType: 'application/pdf',
            contentPath: `statements/${statement.id}/pdf`,
            fresh: true
          },
    [view, statement.id, statement.fileName]
  );

  const [saving, setSaving] = useState(false);
  const save = async () => {
    setSaving(true);
    try {
      const result = await saveDocumentToDevice(doc);
      if (result.status === 'saved') ToastAndroid.show(`Saved ${result.fileName}`, ToastAndroid.SHORT);
    } catch (err) {
      ToastAndroid.show(err instanceof Error ? err.message : 'Could not save the PDF', ToastAndroid.LONG);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal visible animationType="fade" onRequestClose={onClose} statusBarTranslucent>
      <View style={styles.container}>
        <View style={styles.header}>
          <View style={styles.flex}>
            <AppText variant="heading" numberOfLines={1}>
              {title}
            </AppText>
            <AppText variant="caption" muted numberOfLines={1}>
              {statement.fileName}
            </AppText>
          </View>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Save the PDF"
            disabled={saving}
            onPress={() => void save()}
            hitSlop={10}
            style={({ pressed }) => [styles.round, pressed && styles.pressed]}
          >
            {saving ? <ActivityIndicator size="small" color={colors.primary} /> : <Download size={17} color={colors.text} />}
          </Pressable>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Close"
            onPress={onClose}
            hitSlop={10}
            style={({ pressed }) => [styles.round, pressed && styles.pressed]}
          >
            <X size={18} color={colors.text} />
          </Pressable>
        </View>

        {hasOriginal && canRebuild ? (
          <View style={styles.segment}>
            {(['original', 'rebuilt'] as const).map((option) => (
              <Pressable
                key={option}
                accessibilityRole="tab"
                accessibilityState={{ selected: view === option }}
                onPress={() => setView(option)}
                style={[styles.segmentItem, view === option && styles.segmentOn]}
              >
                <AppText variant="caption" weight="semibold" tone={view === option ? 'onPrimary' : 'muted'}>
                  {option === 'original' ? 'Original PDF' : 'Rebuilt from rows'}
                </AppText>
              </Pressable>
            ))}
          </View>
        ) : null}

        {!hasOriginal && !canRebuild ? (
          <View style={styles.centered}>
            <AppText variant="caption" muted style={styles.centeredText}>
              This statement hasn't been read yet, so there is nothing to show.
            </AppText>
          </View>
        ) : (
          <PdfView key={doc.id} doc={doc} />
        )}
      </View>
    </Modal>
  );
}

function PdfView({ doc }: { doc: DocumentFileRef }) {
  const [uri, setUri] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [needsPassword, setNeedsPassword] = useState(false);
  const [typed, setTyped] = useState('');
  const [password, setPassword] = useState<string | undefined>(undefined);
  const [page, setPage] = useState(1);
  const [pageCount, setPageCount] = useState(0);

  useEffect(() => {
    let cancelled = false;
    ensureDocumentCached(doc)
      .then((local) => !cancelled && setUri(local))
      .catch((err: unknown) => !cancelled && setError(err instanceof Error ? err.message : 'Could not load the PDF'));
    return () => {
      cancelled = true;
    };
  }, [doc]);

  if (needsPassword && !password) {
    return (
      <View style={styles.centered}>
        <AppText variant="caption" muted style={styles.centeredText}>
          This statement is locked. Enter its password to view it.
        </AppText>
        <TextInput
          value={typed}
          onChangeText={setTyped}
          onSubmitEditing={() => typed && setPassword(typed)}
          secureTextEntry
          autoFocus
          autoCapitalize="none"
          autoCorrect={false}
          returnKeyType="go"
          placeholder="PDF password"
          placeholderTextColor={colors.faint}
          style={styles.input}
        />
        {error ? (
          <AppText variant="caption" tone="danger">
            {error}
          </AppText>
        ) : null}
      </View>
    );
  }
  if (error) {
    return (
      <View style={styles.centered}>
        <AppText variant="caption" tone="danger" style={styles.centeredText}>
          {error}
        </AppText>
      </View>
    );
  }
  if (!uri) {
    return (
      <View style={styles.centered}>
        <ActivityIndicator color={colors.primary} />
        <AppText variant="caption" muted>
          Opening…
        </AppText>
      </View>
    );
  }
  return (
    <View style={styles.flex}>
      <Pdf
        // a new password needs a fresh document
        key={password ?? 'none'}
        source={{ uri }}
        password={password}
        style={styles.pdf}
        trustAllCerts={false}
        onLoadComplete={(pages) => {
          setPageCount(pages);
          setNeedsPassword(false);
          setError(null);
        }}
        onPageChanged={(current) => setPage(current)}
        onError={(err: unknown) => {
          const message = err instanceof Error ? err.message : String(err);
          if (/password/i.test(message)) {
            setNeedsPassword(true);
            setError(password ? "That password didn't open it." : null);
            setPassword(undefined);
            return;
          }
          setError('This PDF could not be opened');
        }}
      />
      {pageCount > 1 ? (
        <View style={styles.pageBadge}>
          <AppText variant="caption" muted tabular>
            {page} / {pageCount}
          </AppText>
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: colors.background },
  flex: { flex: 1 },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.xxl,
    paddingBottom: spacing.md
  },
  round: {
    width: 34,
    height: 34,
    borderRadius: 17,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  pressed: { opacity: 0.7 },
  segment: {
    flexDirection: 'row',
    marginHorizontal: spacing.lg,
    marginBottom: spacing.md,
    padding: 3,
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong
  },
  segmentItem: {
    flex: 1,
    alignItems: 'center',
    paddingVertical: spacing.sm,
    borderRadius: radii.full
  },
  segmentOn: { backgroundColor: colors.primary },
  centered: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.md,
    paddingHorizontal: spacing.xxl
  },
  centeredText: { textAlign: 'center' },
  input: {
    alignSelf: 'stretch',
    minHeight: 44,
    paddingHorizontal: spacing.md,
    borderRadius: radii.sm,
    backgroundColor: colors.surfaceStrong,
    color: colors.text,
    fontSize: 15
  },
  pdf: { flex: 1, width: '100%', backgroundColor: colors.background },
  pageBadge: {
    position: 'absolute',
    alignSelf: 'center',
    bottom: spacing.xl,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs,
    borderRadius: radii.full,
    backgroundColor: colors.scrim
  }
});
