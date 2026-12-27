import { useMemo, useState } from 'react';
import { ActivityIndicator, Alert, FlatList, Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { useNavigation, useRoute, type RouteProp } from '@react-navigation/native';
import { FileText, Upload } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { EmptyState } from '../../../components/EmptyState';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import type { RootNavigation, RootStackParamList } from '../../../navigation/types';
import { colors, spacing } from '../../../theme';
import { statementIsFor, useStatementList, type PickedPdf } from '../statementApi';
import type { StatementImport } from '../types';
import { confirmDestructive } from '../../../utils/confirm';
import { pickStatements } from '../pickStatements';
import { StatementListItem } from '../components/StatementListItem';
import { UploadStatementSheet } from '../components/UploadStatementSheet';

/**
 * Settings → Statements: upload bank and card statement PDFs, then open one to
 * compare it with the ledger (the web's Settings → Reconcile).
 */
export function ReconcileScreen() {
  const navigation = useNavigation<RootNavigation>();
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const { imports: allImports, isLoading, isRefreshing, error, refresh, upload, remove, retry } = useStatementList();
  // Opened from a card's account page: only its statements, and uploads go to it.
  const cardId = useRoute<RouteProp<RootStackParamList, 'Reconcile'>>().params?.accountId;
  const card = cardId ? accounts.find((a) => a.id === cardId) : undefined;
  const imports = useMemo(
    () => (cardId ? allImports.filter((imp) => statementIsFor(imp, cardId)) : allImports),
    [allImports, cardId]
  );

  const [staged, setStaged] = useState<PickedPdf[]>([]);

  const confirmRemove = (imp: StatementImport) =>
    confirmDestructive(
      'Delete statement',
      `Delete ${imp.fileName}? Transactions already added from it stay.`,
      'Delete',
      () => void remove(imp.id).catch((err: unknown) => Alert.alert('Delete failed', String(err)))
    );

  return (
    <Screen scroll={false} style={layout.gapLg}>
      <StackHeader
        title={card ? `${card.name} statements` : 'Statements'}
        subtitle={card ? 'Upload and check this account’s statements' : 'Compare bank and card statements with your transactions'}
        right={
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Upload a statement"
            style={({ pressed }) => [styles.uploadButton, pressed && styles.pressed]}
            onPress={() => void pickStatements().then((files) => files.length && setStaged(files))}
          >
            <Upload size={18} color={colors.onPrimary} />
          </Pressable>
        }
      />

      {error ? (
        <AppText variant="caption" tone="danger" style={styles.error}>
          {error}
        </AppText>
      ) : null}

      {isLoading ? (
        <View style={styles.loading}>
          <ActivityIndicator color={colors.primary} />
        </View>
      ) : (
        <FlatList
          data={imports}
          keyExtractor={(item) => item.id}
          renderItem={({ item }) => (
            <StatementListItem
              statement={item}
              accounts={accounts}
              onOpen={() => navigation.navigate('Statement', { id: item.id })}
              onRemove={() => confirmRemove(item)}
              onRetry={() => void retry(item.id).catch((err: unknown) => Alert.alert('Retry failed', String(err)))}
            />
          )}
          contentContainerStyle={styles.list}
          showsVerticalScrollIndicator={false}
          refreshControl={<RefreshControl refreshing={isRefreshing} onRefresh={refresh} tintColor={colors.primary} />}
          ListEmptyComponent={
            <EmptyState
              icon={<FileText size={26} color={colors.primary} />}
              title="No statements yet"
              body="Upload a bank or card statement PDF, or a CSV exported from your bank. Pennywise reads it and shows which rows match your transactions and which are missing."
            />
          }
          ListFooterComponent={
            imports.length ? (
              <AppText variant="caption" tone="faint" style={styles.hint}>
                Long-press a statement to delete it.
              </AppText>
            ) : null
          }
        />
      )}

      <UploadStatementSheet
        files={staged}
        accounts={accounts}
        initialAccountId={cardId ?? ''}
        upload={upload}
        onClose={() => setStaged([])}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  uploadButton: {
    width: 38,
    height: 38,
    borderRadius: 19,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.primary
  },
  pressed: { opacity: 0.75 },
  error: { marginTop: -spacing.sm },
  loading: { paddingTop: spacing.xxl, alignItems: 'center' },
  list: { gap: spacing.sm, paddingBottom: spacing.xxl },
  hint: { textAlign: 'center', marginTop: spacing.md }
});
