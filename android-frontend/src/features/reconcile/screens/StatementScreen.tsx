import { useState } from 'react';
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, ToastAndroid, View } from 'react-native';
import { useNavigation, useRoute, type RouteProp } from '@react-navigation/native';
import { AlertCircle, Eye, FileText, Trash2 } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { PickerModal } from '../../../components/Picker';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import { apiClient } from '../../../utils/api';
import type { RootStackParamList } from '../../../navigation/types';
import { colors, radii, spacing } from '../../../theme';
import type { CategoryTarget } from '../components/CategoryButton';
import { SectionView } from '../components/SectionView';
import { StatementPdfPane, type PageRequest } from '../components/StatementPdfPane';
import { StatementIdentityView } from '../components/StatementIdentityView';
import { StatementViewer, statementHasOriginalPdf } from '../components/StatementViewer';
import { useStatementReconciliation } from '../statementApi';
import type { StatementCreateItem } from '../types';
import { longDay, statementIdentity } from '../statementIdentity';
import { confirmDestructive } from '../../../utils/confirm';
import { errorText } from '../../../utils/errors';
import { useCategoryChoices } from '../useCategoryChoices';
import { StatementFailed, StatementReading } from '../components/StatementState';

/** One statement compared with the ledger, section by section (the web's StatementReconcile detail). */
export function StatementScreen() {
  const navigation = useNavigation();
  const { params } = useRoute<RouteProp<RootStackParamList, 'Statement'>>();
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const { data, isLoading, error, reload, setSectionAccount, createMissing, linkRow, unlinkRow, setRowEMI, addDifference } =
    useStatementReconciliation(params.id);

  // the PDF pinned above the rows, to check what was read against it
  const [comparing, setComparing] = useState(false);
  // the statement full screen: its PDF, or the rows drawn as one
  const [viewing, setViewing] = useState(false);
  const [pageRequest, setPageRequest] = useState<PageRequest | null>(null);
  // One category picker for the whole screen; the section says what it's for.
  const [categoryTarget, setCategoryTarget] = useState<CategoryTarget | null>(null);

  const { categoryOptions, categoryName } = useCategoryChoices();

  const imp = data?.import;
  // a bank's CSV export has no pages to show
  const hasPdf = !!imp && statementHasOriginalPdf(imp);
  const sections = data?.sections ?? [];

  const remove = () =>
    confirmDestructive(
      'Delete statement',
      `Delete ${imp?.fileName}? Transactions already added from it stay.`,
      'Delete',
      () => {
        void (async () => {
          try {
            await apiClient.delete(`statements/${params.id}`);
            navigation.goBack();
          } catch (err) {
            Alert.alert('Delete failed', errorText(err, String(err)));
          }
        })();
      }
    );

  const retry = async () => {
    try {
      await apiClient.post(`statements/${params.id}/retry`, {});
      await reload();
    } catch (err) {
      Alert.alert('Retry failed', errorText(err, String(err)));
    }
  };

  const create = async (items: StatementCreateItem[]) => {
    const res = await createMissing(items);
    const parts: string[] = [];
    if (res.skipped.length) parts.push(`${res.skipped.length} already there`);
    if (res.failed.length) parts.push(`${res.failed.length} failed`);
    ToastAndroid.show(
      `Added ${res.created.length} transaction${res.created.length === 1 ? '' : 's'}${parts.length ? ` (${parts.join(', ')})` : ''}`,
      ToastAndroid.LONG
    );
  };

  const body = (
    <>
      {isLoading && !data ? <ActivityIndicator color={colors.primary} style={styles.loading} /> : null}
      {error ? (
        <AppText variant="caption" tone="danger">
          {error}
        </AppText>
      ) : null}

      {imp?.status === 'processing' ? <StatementReading statement={imp} /> : null}

      {imp?.status === 'failed' ? <StatementFailed statement={imp} onRetry={() => void retry()} /> : null}

      {imp?.status === 'ready' ? (
        <>
          {sections[0] ? (
            <StatementIdentityView
              large
              identity={statementIdentity(sections[0], accounts)}
              more={sections.length - 1}
            />
          ) : null}
          {imp.originalPrivate && <Caption>The original statement is private.</Caption>}
          {imp.droppedRows > 0 ? (
            <View style={styles.warning}>
              <AlertCircle size={16} color={colors.warning} />
              <AppText variant="caption" style={layout.fill}>
                {imp.droppedRows} row{imp.droppedRows === 1 ? '' : 's'} had an unreadable date or amount and{' '}
                {imp.droppedRows === 1 ? 'was' : 'were'} left out.
              </AppText>
            </View>
          ) : null}
          {sections.length === 0 ? (
            <AppText muted>No transactions were found in this statement.</AppText>
          ) : null}
          {sections.map((section) => (
            <SectionView
              key={section.index}
              statementId={imp.id}
              section={section}
              accounts={accounts}
              showIdentity={sections.length > 1}
              categoryName={categoryName}
              onPickCategory={setCategoryTarget}
              onAccountChange={(accountId) => setSectionAccount(section.index, accountId)}
              onCreate={create}
              onLink={linkRow}
              onUnlink={unlinkRow}
              onSetEMI={setRowEMI}
              onAddDifference={addDifference}
              onShowPage={
                hasPdf
                  ? (page) => {
                      setComparing(true);
                      setPageRequest({ page, at: Date.now() });
                    }
                  : undefined
              }
            />
          ))}
        </>
      ) : null}
    </>
  );

  return (
    <Screen scroll={!comparing} style={layout.gapLg}>
      <StackHeader
        title="Statement"
        subtitle={imp ? `${imp.fileName} · uploaded ${longDay(imp.createdAt)}` : undefined}
        right={
          <View style={layout.columns}>
            {hasPdf ? (
              <Pressable
                accessibilityLabel={comparing ? 'Hide the PDF' : 'Compare with the PDF'}
                hitSlop={8}
                style={[layout.iconButton, comparing && layout.tintPrimary]}
                onPress={() => setComparing(!comparing)}
              >
                <Eye size={18} color={comparing ? colors.primary : colors.text} />
              </Pressable>
            ) : null}
            {imp && !imp.originalPrivate && (hasPdf || imp.status === 'ready') ? (
              <Pressable
                accessibilityLabel="View the statement"
                hitSlop={8}
                style={layout.iconButton}
                onPress={() => setViewing(true)}
              >
                <FileText size={18} color={colors.text} />
              </Pressable>
            ) : null}
            {imp && !imp.originalPrivate && <Pressable accessibilityLabel="Delete statement" hitSlop={8} style={layout.iconButton} onPress={remove}>
              <Trash2 size={18} color={colors.danger} />
            </Pressable>}
          </View>
        }
      />

      {comparing && imp && hasPdf ? (
        <StatementPdfPane
          statementId={imp.id}
          fileName={imp.fileName}
          request={pageRequest}
          onClose={() => setComparing(false)}
        />
      ) : null}
      {comparing ? (
        <ScrollView style={layout.fill} contentContainerStyle={styles.compareBody} showsVerticalScrollIndicator={false}>
          {body}
        </ScrollView>
      ) : (
        body
      )}

      {viewing && imp && !imp.originalPrivate ? (
        <StatementViewer
          statement={imp}
          title={sections[0] ? statementIdentity(sections[0], accounts).name : 'Statement'}
          onClose={() => setViewing(false)}
        />
      ) : null}

      <PickerModal
        visible={categoryTarget !== null}
        title="Category"
        options={categoryOptions}
        selectedId={categoryTarget?.current || null}
        searchPlaceholder="Search categories"
        clearLabel="Uncategorized"
        onSelect={(id) => {
          categoryTarget?.onSelect(id ?? '');
          setCategoryTarget(null);
        }}
        onClose={() => setCategoryTarget(null)}
      />

    </Screen>
  );
}

const styles = StyleSheet.create({
  compareBody: { gap: spacing.lg, paddingBottom: spacing.xxl },
  loading: { marginTop: spacing.xxl },
  warning: {
    flexDirection: 'row',
    gap: spacing.sm,
    alignItems: 'flex-start',
    padding: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.warningMuted
  }
});
